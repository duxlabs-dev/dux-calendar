package microsoft

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"time"

	"golang.org/x/oauth2"

	cal "github.com/duxlabs-dev/dux-calendar/core/internal/calendar"
	"github.com/duxlabs-dev/dux-calendar/core/internal/oauth"
	"github.com/duxlabs-dev/dux-calendar/core/internal/providers/oauthbase"
	"github.com/duxlabs-dev/dux-go/log"
)

const (
	graphBase      = "https://graph.microsoft.com/v1.0"
	snapshotPrefix = "snapshot "
)

type Provider struct {
	account    cal.Account
	httpClient *http.Client
	masters    map[string]graphEvent
	notices    []string
}

func (p *Provider) Notices() []string { return p.notices }

// isForbidden reports whether err is a Graph 403, i.e. the To Do permission was
// not granted, so task discovery can degrade to a soft notice instead of
// failing the whole account.
func isForbidden(err error) bool {
	var ge *graphError
	return errors.As(err, &ge) && ge.Status == http.StatusForbidden
}

func New(ctx context.Context, account cal.Account, secrets cal.SecretStore) (*Provider, error) {
	src, err := oauthbase.LoadTokenSource(ctx, secrets, account, SecretKeyApp, SecretKeyToken,
		func(c oauth.MicrosoftAppCredentials) *oauth2.Config { return oauth.MicrosoftConfig(c, "") })
	if err != nil {
		return nil, err
	}

	return &Provider{
		account:    account,
		httpClient: oauth2.NewClient(ctx, src),
		masters:    make(map[string]graphEvent),
	}, nil
}

func (p *Provider) Kind() cal.AccountKind { return cal.AccountMicrosoft }
func (p *Provider) Account() cal.Account  { return p.account }

type graphError struct {
	Status  int
	Code    string
	Message string
}

func (e *graphError) Error() string {
	return fmt.Sprintf("graph api error %d (%s): %s", e.Status, e.Code, e.Message)
}

func classifyAuthErr(err error) error {
	return oauthbase.ClassifyAuthErr(err, func(e error) bool {
		var ge *graphError
		return errors.As(e, &ge) && ge.Status == http.StatusUnauthorized
	})
}

func (p *Provider) doJSON(ctx context.Context, method, reqURL string, body any, out any) error {
	var reqBody io.Reader
	if body != nil {
		data, err := json.Marshal(body)
		if err != nil {
			return fmt.Errorf("encode request body: %w", err)
		}
		reqBody = bytes.NewReader(data)
	}

	req, err := http.NewRequestWithContext(ctx, method, reqURL, reqBody)
	if err != nil {
		return err
	}
	req.Header.Set("Accept", "application/json")
	req.Header.Set("Prefer", `outlook.timezone="UTC"`)
	if body != nil {
		req.Header.Set("Content-Type", "application/json")
	}

	res, err := p.httpClient.Do(req)
	if err != nil {
		return err
	}
	defer res.Body.Close()

	if res.StatusCode >= http.StatusBadRequest {
		var ge struct {
			Error struct {
				Code    string `json:"code"`
				Message string `json:"message"`
			} `json:"error"`
		}
		data, _ := io.ReadAll(io.LimitReader(res.Body, 1<<20))
		_ = json.Unmarshal(data, &ge)
		return &graphError{Status: res.StatusCode, Code: ge.Error.Code, Message: ge.Error.Message}
	}

	if res.StatusCode == http.StatusNoContent || out == nil {
		return nil
	}
	return json.NewDecoder(res.Body).Decode(out)
}

type graphCalendar struct {
	ID       string `json:"id"`
	Name     string `json:"name"`
	HexColor string `json:"hexColor"`
	CanEdit  bool   `json:"canEdit"`
}

func (p *Provider) ListCalendars(ctx context.Context) ([]cal.Calendar, error) {
	p.notices = nil
	var out []cal.Calendar
	next := graphBase + "/me/calendars?$top=100"
	for next != "" {
		var page struct {
			Value    []graphCalendar `json:"value"`
			NextLink string          `json:"@odata.nextLink"`
		}
		if err := p.doJSON(ctx, http.MethodGet, next, nil, &page); err != nil {
			return nil, fmt.Errorf("list microsoft calendars: %w", classifyAuthErr(err))
		}

		for _, item := range page.Value {
			c := cal.Calendar{
				AccountID: p.account.ID,
				RemoteID:  item.ID,
				Name:      item.Name,
				ReadOnly:  !item.CanEdit,
			}
			if item.HexColor != "" && item.HexColor != "auto" {
				c.Color = item.HexColor
			}
			out = append(out, c)
		}
		next = page.NextLink
	}

	taskLists, err := p.listTodoLists(ctx)
	switch {
	case err != nil && isForbidden(err):
		p.notices = append(p.notices, cal.NoticeTasksUnavailable)
		log.Warnf("account %s: Microsoft To Do not permitted, syncing calendars only: %v", p.account.ID, err)
		return out, nil
	case err != nil:
		return nil, fmt.Errorf("list microsoft todo lists: %w", classifyAuthErr(err))
	}
	return append(out, taskLists...), nil
}

type graphEventPage struct {
	Value     []graphEvent `json:"value"`
	NextLink  string       `json:"@odata.nextLink"`
	DeltaLink string       `json:"@odata.deltaLink"`
}

func (p *Provider) Sync(ctx context.Context, c cal.Calendar, cursor cal.SyncCursor) (*cal.SyncResult, error) {
	if c.HoldsTasks() {
		return p.syncTasks(ctx, c)
	}
	reqURL, snapshot := deltaURL(c, cursor)

	var page graphEventPage
	if err := p.doJSON(ctx, http.MethodGet, reqURL, nil, &page); err != nil {
		var ge *graphError
		if errors.As(err, &ge) && ge.Status == http.StatusGone && cursor.Token != "" {
			return p.Sync(ctx, c, cal.SyncCursor{CalendarID: cursor.CalendarID})
		}
		return nil, fmt.Errorf("microsoft delta sync: %w", classifyAuthErr(err))
	}

	result := &cal.SyncResult{
		Cursor:       cal.SyncCursor{CalendarID: cursor.CalendarID},
		FullSnapshot: snapshot,
	}
	for _, item := range page.Value {
		switch {
		case item.Removed != nil:
			result.Changes = append(result.Changes, cal.EventChange{Type: cal.ChangeDelete, RemoteID: item.ID})
		case item.Type == "seriesMaster":
			// Graph already expands the series into occurrences; the master
			// is only kept around to fill in their trimmed-down properties.
			// Occurrence ids encode their date, so a rescheduled series
			// re-arrives under new ids with no @removed for the old ones —
			// flag the series so the engine drops the stale rows.
			p.masters[item.ID] = item
			result.SeriesTouched = append(result.SeriesTouched, item.ID)
		default:
			ev := graphToEvent(p.hydrateOccurrence(ctx, item))
			result.Changes = append(result.Changes, cal.EventChange{Type: cal.ChangeUpsert, Event: &ev})
		}
	}

	switch {
	case page.NextLink != "":
		result.More = true
		result.Cursor.Token = page.NextLink
		if snapshot {
			result.Cursor.Token = snapshotPrefix + page.NextLink
		}
	case page.DeltaLink != "":
		result.Cursor.Token = page.DeltaLink
	}
	return result, nil
}

// hydrateOccurrence fills occurrence/exception items from their series
// master: delta responses trim occurrences down to little more than id,
// times, and seriesMasterId.
func (p *Provider) hydrateOccurrence(ctx context.Context, item graphEvent) graphEvent {
	if item.SeriesMasterID == "" || item.Subject != "" {
		return item
	}

	master, ok := p.masters[item.SeriesMasterID]
	if !ok {
		fetched, err := p.fetchEvent(ctx, item.SeriesMasterID)
		if err != nil {
			return item
		}
		p.masters[item.SeriesMasterID] = fetched
		master = fetched
	}

	item.Subject = master.Subject
	if item.BodyPreview == "" {
		item.BodyPreview = master.BodyPreview
	}
	if item.Location == nil {
		item.Location = master.Location
	}
	if item.WebLink == "" {
		item.WebLink = master.WebLink
	}
	if item.Organizer == nil {
		item.Organizer = master.Organizer
	}
	if len(item.Attendees) == 0 {
		item.Attendees = master.Attendees
	}
	if item.ShowAs == "" {
		item.ShowAs = master.ShowAs
	}
	if item.Sensitivity == "" {
		item.Sensitivity = master.Sensitivity
	}
	return item
}

func (p *Provider) fetchEvent(ctx context.Context, id string) (graphEvent, error) {
	var out graphEvent
	err := p.doJSON(ctx, http.MethodGet, graphBase+"/me/events/"+url.PathEscape(id), nil, &out)
	return out, err
}

func deltaURL(c cal.Calendar, cursor cal.SyncCursor) (reqURL string, snapshot bool) {
	switch {
	case cursor.Token == "":
		now := time.Now().UTC()
		q := url.Values{
			"startDateTime": {now.AddDate(-1, 0, 0).Format(time.RFC3339)},
			"endDateTime":   {now.AddDate(2, 0, 0).Format(time.RFC3339)},
		}
		return graphBase + "/me/calendars/" + url.PathEscape(c.RemoteID) + "/calendarView/delta?" + q.Encode(), true
	case strings.HasPrefix(cursor.Token, snapshotPrefix):
		return strings.TrimPrefix(cursor.Token, snapshotPrefix), true
	default:
		return cursor.Token, false
	}
}

func (p *Provider) ListEvents(ctx context.Context, c cal.Calendar, opts cal.ListEventsOptions) ([]cal.Event, error) {
	limit := opts.Limit
	if limit <= 0 {
		limit = 250
	}

	now := time.Now().UTC()
	start, end := opts.Start, opts.End
	if start.IsZero() {
		start = now.AddDate(-1, 0, 0)
	}
	if end.IsZero() {
		end = now.AddDate(2, 0, 0)
	}

	q := url.Values{
		"startDateTime": {start.UTC().Format(time.RFC3339)},
		"endDateTime":   {end.UTC().Format(time.RFC3339)},
		"$top":          {strconv.Itoa(limit)},
	}
	next := graphBase + "/me/calendars/" + url.PathEscape(c.RemoteID) + "/calendarView?" + q.Encode()

	var out []cal.Event
	for next != "" && len(out) < limit {
		var page graphEventPage
		if err := p.doJSON(ctx, http.MethodGet, next, nil, &page); err != nil {
			return nil, fmt.Errorf("list microsoft events: %w", err)
		}
		for _, item := range page.Value {
			if len(out) >= limit {
				break
			}
			out = append(out, graphToEvent(item))
		}
		next = page.NextLink
	}
	return out, nil
}

func (p *Provider) CreateEvent(ctx context.Context, c cal.Calendar, ev *cal.Event) (*cal.Event, error) {
	var created graphEvent
	reqURL := graphBase + "/me/calendars/" + url.PathEscape(c.RemoteID) + "/events"
	if err := p.doJSON(ctx, http.MethodPost, reqURL, eventToGraph(ev), &created); err != nil {
		return nil, fmt.Errorf("microsoft create event: %w", err)
	}

	out := graphToEvent(created)
	out.ID = ev.ID
	out.CalendarID = ev.CalendarID
	if created.Recurrence != nil {
		out.Recurrence = ev.Recurrence
	}
	return &out, nil
}

func (p *Provider) UpdateEvent(ctx context.Context, c cal.Calendar, ev *cal.Event) (*cal.Event, error) {
	if ev.RemoteID == "" {
		return nil, errors.New("microsoft update event: missing remote id")
	}

	var updated graphEvent
	reqURL := graphBase + "/me/events/" + url.PathEscape(ev.RemoteID)
	if err := p.doJSON(ctx, http.MethodPatch, reqURL, eventToGraph(ev), &updated); err != nil {
		return nil, fmt.Errorf("microsoft update event: %w", err)
	}

	out := graphToEvent(updated)
	out.ID = ev.ID
	out.CalendarID = ev.CalendarID
	if updated.Recurrence != nil {
		out.Recurrence = ev.Recurrence
	}
	return &out, nil
}

func (p *Provider) DeleteEvent(ctx context.Context, c cal.Calendar, ev cal.Event) error {
	if ev.RemoteID == "" {
		return errors.New("microsoft delete event: missing remote id")
	}

	reqURL := graphBase + "/me/events/" + url.PathEscape(ev.RemoteID)
	err := p.doJSON(ctx, http.MethodDelete, reqURL, nil, nil)
	var ge *graphError
	if errors.As(err, &ge) && ge.Status == http.StatusNotFound {
		return nil
	}
	if err != nil {
		return fmt.Errorf("microsoft delete event: %w", err)
	}
	return nil
}

// RespondToEvent submits the RSVP through Graph's accept/decline/tentativelyAccept
// actions, which also notify the organizer. They return 202 with no body, so the
// reply is stamped locally and reconciled on the next sync.
func (p *Provider) RespondToEvent(ctx context.Context, c cal.Calendar, ev *cal.Event, response string) (*cal.Event, error) {
	if ev.RemoteID == "" {
		return nil, errors.New("microsoft respond event: missing remote id")
	}

	action := graphRSVPAction(response)
	if action == "" {
		return nil, fmt.Errorf("microsoft respond event: unsupported response %q", response)
	}

	out := *ev
	remoteID := ev.RemoteID
	if !ev.OriginalStart.IsZero() && ev.RecurringID != "" && ev.RemoteID == ev.RecurringID {
		instanceID, err := p.occurrenceID(ctx, ev)
		if err != nil {
			return nil, err
		}
		remoteID = instanceID
		out.UID = instanceID
		out.RemoteID = instanceID
	}

	reqURL := graphBase + "/me/events/" + url.PathEscape(remoteID) + "/" + action
	if err := p.doJSON(ctx, http.MethodPost, reqURL, map[string]any{"sendResponse": true}, nil); err != nil {
		return nil, fmt.Errorf("microsoft respond event: %w", classifyAuthErr(err))
	}

	if self := cal.SelfAttendeeIndex(out.Attendees, p.account.SelfEmail()); self >= 0 {
		out.Attendees[self].Status = response
	}
	return &out, nil
}

// occurrenceID resolves the Graph id of the series instance starting at
// ev.OriginalStart, which accept/decline actions require in place of the
// master's id.
func (p *Provider) occurrenceID(ctx context.Context, ev *cal.Event) (string, error) {
	window := url.Values{
		"startDateTime": {ev.OriginalStart.UTC().Format(time.RFC3339)},
		"endDateTime":   {ev.OriginalStart.UTC().Add(24 * time.Hour).Format(time.RFC3339)},
	}
	next := graphBase + "/me/events/" + url.PathEscape(ev.RemoteID) + "/instances?" + window.Encode()

	for next != "" {
		var page graphEventPage
		if err := p.doJSON(ctx, http.MethodGet, next, nil, &page); err != nil {
			return "", fmt.Errorf("microsoft list instances: %w", classifyAuthErr(err))
		}
		for _, g := range page.Value {
			if graphOriginalStart(g).Equal(ev.OriginalStart) {
				return g.ID, nil
			}
		}
		next = page.NextLink
	}
	return "", fmt.Errorf("microsoft respond event: no instance at %s", ev.OriginalStart.UTC().Format(time.RFC3339))
}

// Graph's originalStart for all-day occurrences is unverified, so those keep
// matching on their current start.
func graphOriginalStart(g graphEvent) time.Time {
	if g.IsAllDay {
		return graphToEvent(g).Start
	}
	original, err := time.Parse(time.RFC3339, g.OriginalStart)
	if err != nil {
		return graphToEvent(g).Start
	}
	return original
}

func graphRSVPAction(canonical string) string {
	switch canonical {
	case cal.ResponseAccepted:
		return "accept"
	case cal.ResponseDeclined:
		return "decline"
	case cal.ResponseTentative:
		return "tentativelyAccept"
	default:
		return ""
	}
}

func (p *Provider) Close() error { return nil }
