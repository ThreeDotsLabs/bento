//go:build !darwin

package appmenu

const Supported = false

func addRestart() {}

func addQuit() {}

func addQuitAndEnd(string) {}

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

func addKeyboardShortcuts() {}

func addShareFeedback() {}

func addWhatsNew() {}

func addDocs() {}

func addInstallCommand() {}

func showInstallCommand(bool) {}

func setShareFeedback(string) {}

func addStar() {}

func addSecure() {}

func setSecure(bool, bool, string) {}

func addAwake(string) {}

func setAwake(bool) {}
