package tokens

func Numbered(query string) string {
	return (&SQL{numbered: true}).q(query)
}
