package changelog

type Fetched struct {
	Feed    Feed
	Have    bool
	Loading bool
	Err     string
}
