package sandbox

import (
	"crypto/sha256"
	"encoding/hex"
)

const KindHelper = "helper"

const CnfDir = HelperDir + "/cnf"

func HelperVolume(install, arch string, bin []byte) string {
	sum := sha256.Sum256(bin)
	return volumeName(install, "", "helper", arch+"-"+hex.EncodeToString(sum[:6]))
}

func HelperMount(volume string) Mount {
	return Mount{Kind: Volume, Source: volume, Target: HelperDir, ReadOnly: true, Why: "bento-agent"}
}

func WhoamiProbe(image, user, helperVolume string, labels map[string]string) OneShot {
	return OneShot{
		Image: image, User: user, Entrypoint: []string{Helper}, Cmd: []string{"whoami"},
		Mounts: []Mount{HelperMount(helperVolume)}, Labels: labels, Network: "none",
	}
}

func CnfMount(dir string) Mount {
	return Mount{Kind: Bind, Source: dir, Target: CnfDir, ReadOnly: true, Why: "bento's command-not-found hook"}
}
