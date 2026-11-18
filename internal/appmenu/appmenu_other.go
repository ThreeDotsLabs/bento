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

func setUndo(string, bool, bool) {}

func addSettings() {}

func addNewSpace() {}

func addSetUp() {}

func setSetUp(string) {}
