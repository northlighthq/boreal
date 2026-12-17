package jumplist

type Item struct {
	Title string
	Args  string
	Icon  string
}

type Category struct {
	Title string
	Items []Item
}

type Menu struct {
	Categories []Category
	Tasks      []Item
}
