package categories

type Category struct {
	ID    string  `json:"id"`
	Name  string  `json:"name"`
	Type  string  `json:"type"`
	Icon  *string `json:"icon"`
	Color *string `json:"color"`
}
