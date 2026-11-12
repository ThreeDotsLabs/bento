//go:build !darwin

package appmenu

const Supported = false

func addRestart() {}

func addQuit() {}

func addRebuild(withBuild bool) {}

func addAppearance([]string) {}

func tickAppearance(int) {}

func addUndo() {}

func addHelp() {}

func showWatchDemo(bool) {}

func setUndo(string, bool, bool) {}

func addSettings() {}

func addNewSpace() {}
