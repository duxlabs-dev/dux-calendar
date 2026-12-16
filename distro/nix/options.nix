{
  config,
  lib,
  dcalPkgs,
  ...
}:
let
  inherit (lib) types;
in
{
  imports = [
    (lib.mkRemovedOptionModule [
      "programs"
      "dank-calendar"
      "quickshell"
      "package"
    ] "The Quickshell runtime is embedded in dcal as dux-qt-runtime; set programs.dank-calendar.duxQtRuntime.package instead.")
    (lib.mkRenamedOptionModule
      [ "programs" "dank-calendar" "duxQtBase" "package" ]
      [ "programs" "dank-calendar" "duxQtRuntime" "package" ]
    )
  ];

  options.programs.dank-calendar = {
    enable = lib.mkEnableOption "Dux Calendar";

    package = lib.mkOption {
      type = types.package;
      default = dcalPkgs.dankcalendar.override { duxQtRuntime = config.programs.dank-calendar.duxQtRuntime.package; };
      defaultText = lib.literalExpression "dcalPkgs.dankcalendar.override { duxQtRuntime = config.programs.dank-calendar.duxQtRuntime.package; }";
      description = "The Dux Calendar package to use (defaults to be built from source against duxQtRuntime.package)";
    };

    duxQtRuntime = {
      package = lib.mkPackageOption dcalPkgs "dux-qt-runtime" {
        extraDescription = "The Quickshell runtime library embedded in the dcal package (defaults to the pinned dux-qt-runtime flake input, built against this system's nixpkgs).";
      };
    };

    systemd = {
      enable = lib.mkEnableOption "Dux Calendar systemd startup";

      target = lib.mkOption {
        type = types.str;
        default = "graphical-session.target";
        description = "Systemd target that will automatically start dcal.";
      };

      restartIfChanged = lib.mkOption {
        type = types.bool;
        default = true;
        description = "Auto-restart dcal.service when dank-calendar changes";
      };
    };
  };
}
