package tokens

func QueryOf(numbered bool, query string) string {
	return (&SQL{numbered: numbered}).q(query)
}
