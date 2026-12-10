package said

import "regexp"

var dockerSignOffs = []signOff{
	{name: "docker's help line", line: regexp.MustCompile(`^(Run|See) 'docker( [\w-]+)* --help'`)},
	{name: "docker's usage line", line: regexp.MustCompile(`^Usage:\s+docker\b`)},
	{name: "the legacy builder's deprecation", line: regexp.MustCompile(`^DEPRECATED: The legacy builder is deprecated`)},
	{name: "buildx's install line", line: regexp.MustCompile(`^Install the buildx component to build images with BuildKit:?$`)},
	{name: "buildx's link", line: regexp.MustCompile(`^https://docs\.docker\.com/go/buildx/?$`)},
	{name: "BuildKit's exit code", line: regexp.MustCompile(`did not complete successfully: exit code: \d+$`), fact: true},
	{name: "the legacy builder's exit code", line: regexp.MustCompile(`returned a non-zero code: \d+$`), fact: true},
	{name: "BuildKit's progress", line: regexp.MustCompile(`^#\d+( |$)`)},
	{name: "BuildKit's excerpt rule", line: regexp.MustCompile(`^-{3,}$`)},
	{name: "BuildKit's failed step", line: regexp.MustCompile(`^> \[[^\]]+\] `)},
	{name: "BuildKit's Dockerfile line", line: regexp.MustCompile(`^Dockerfile[\w.-]*:\d+$`)},
	{name: "an excerpt's source line", line: regexp.MustCompile(`^\d+ \|`)},
	{name: "the legacy builder's steps", line: regexp.MustCompile(`^(Step \d+/\d+ : |---> |Removing intermediate container |Sending build context to Docker daemon)`)},
	{name: "compose's progress", line: regexp.MustCompile(`^([✔✘⠿]\s+)?(Container|Network|Volume|Image|Service) \S+\s+(Creating|Created|Starting|Started|Stopping|Stopped|Removing|Removed|Recreate|Recreated|Running|Waiting|Healthy|Exited|Restarting|Killing|Killed|Pulling|Pulled|Building|Built|upping|Up-to-date)$`)},
	{name: "docker run's pull notice", line: regexp.MustCompile(`^Unable to find image '.*' locally$`)},
	{name: "docker pull's progress", line: regexp.MustCompile(`^([0-9a-f]{12}: (Pulling fs layer|Waiting|Downloading|Verifying Checksum|Download complete|Extracting|Pull complete|Already exists)|Digest: sha256:|Status: (Downloaded newer image|Image is up to date) for |[\w./:-]+: Pulling from )`)},
}

var dockerMarks = []mark{
	{name: "docker's unknown flag", line: regexp.MustCompile(`^unknown (shorthand )?flag: `), rank: marked},
	{name: "the daemon's answer", line: regexp.MustCompile(`Error response from daemon: `), rank: marked},
	{name: "no daemon", line: regexp.MustCompile(`^Cannot connect to the Docker daemon `), rank: marked},
}
