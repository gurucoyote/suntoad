package docxhtml

// Reading a .docx as HTML.
//
// The document model and the renderer come from notker, this house's docx tool:
// a .docx knows which paragraph is a heading and on what level, which run is
// bold or italic, which paragraph belongs to a list and which label it carries,
// where a picture stands. Markdown can say part of that; HTML can say all of it.
//
// What is here is the reading half only - the editing commands stayed in notker.
// notker remains the tool that changes documents; this package reads them.

// HTML turns a .docx into one HTML page. The bytes are what a download or a file
// gives; nothing is written beside them.
func HTML(data []byte) (string, error) {
	d, err := openBytes(data)
	if err != nil {
		return "", err
	}
	defer d.Close()
	return d.htmlPage(), nil
}

// Close releases the archive. A document read from bytes has nothing to close,
// which is why the nil case is not an error.
func (d *doc) Close() error {
	if d.zr == nil {
		return nil
	}
	return d.zr.Close()
}
