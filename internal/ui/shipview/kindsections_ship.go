package shipview

var mergeLineSections = map[string]string{
	"checks": "standing", "review": "standing", "branch": "standing", "moved": "standing",
	"commits": "landing", "files": "landing", "closes": "landing",
	"commit": "commit", "when": "when", "stack": "stack",
}
