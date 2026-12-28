package model

// Paged has the paging fields of a list.
type Paged struct {
	PageInterface
	TotalRows   uint `json:"totalRows"`
	CurrentPage uint `json:"currentPage"`
	CurrentSize uint `json:"currentSize"`
}

// GetTotalRows returns the number of entries on all pages.
func (p *Paged) GetTotalRows() uint {
	return p.TotalRows
}

// GetCurrentPage returns the number of this page, starting at 1.
func (p *Paged) GetCurrentPage() uint {
	return p.CurrentPage
}

// PageInterface is implemented by every page of a list.
type PageInterface interface {
	GetTotalRows() uint
	GetCurrentPage() uint
}
