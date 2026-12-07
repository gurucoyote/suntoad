// Package engine wraps ingot's pure-Go OCR pipeline: a DBNet detector, a
// CTC recognizer and the optional direction classifier. Everything above this
// package (blocks, orientation, output) works with the types defined here and
// never touches the model runtime directly.
package engine

import (
	"fmt"
	"image"

	"github.com/gurucoyote/suntoad/internal/ocr/cv"

	"github.com/giraffesyo/ingot/models/ocr"
)

// Config names the model files. Detection and recognition are separate files,
// the dictionary belongs to the recognizer.
type Config struct {
	DetPath  string
	RecPath  string
	DictPath string
	ClsPath  string // optional direction classifier
}

// Line is one recognised text line with its box on the page.
type Line struct {
	Quad  [4]cv.Pt
	Text  string
	Score float64
}

// Engine holds the loaded models.
type Engine struct {
	det  *ocr.Detector
	pipe *ocr.Pipeline
}

// Open loads the models. Loading takes seconds, so callers keep one Engine.
func Open(cfg Config) (*Engine, error) {
	if cfg.DetPath == "" || cfg.RecPath == "" || cfg.DictPath == "" {
		return nil, fmt.Errorf("engine: det, rec and dict paths are required")
	}
	det, err := ocr.NewDetector(cfg.DetPath)
	if err != nil {
		return nil, fmt.Errorf("engine: detector: %w", err)
	}
	pipe, err := ocr.NewPipeline(cfg.DetPath, cfg.RecPath, cfg.DictPath)
	if err != nil {
		return nil, fmt.Errorf("engine: pipeline: %w", err)
	}
	if cfg.ClsPath != "" {
		if err := pipe.EnableClassifier(cfg.ClsPath); err != nil {
			return nil, fmt.Errorf("engine: classifier: %w", err)
		}
	}
	return &Engine{det: det, pipe: pipe}, nil
}

// Lines detects and recognises all text on the page, returned in reading order
// as ingot defines it (top to bottom, then left to right).
func (e *Engine) Lines(img image.Image) ([]Line, error) {
	res, err := e.pipe.Run(img)
	if err != nil {
		return nil, err
	}
	out := make([]Line, len(res))
	for i, r := range res {
		out[i] = Line{Quad: toCvQuad(r.Box.Pts), Text: r.Text, Score: r.Conf}
	}
	return out, nil
}

// DetectBoxes returns the boxes of ingot's own post-processing.
func (e *Engine) DetectBoxes(img image.Image) ([]cv.Box, error) {
	boxes, err := e.det.Detect(img)
	if err != nil {
		return nil, err
	}
	out := make([]cv.Box, len(boxes))
	for i, b := range boxes {
		out[i] = cv.Box{Quad: toCvQuad(b.Pts), Score: b.Score}
	}
	return out, nil
}

// ProbMap runs only the detector and hands back the raw probability map with
// its scale factors, so callers can run gohkr's own post-processing on it.
func (e *Engine) ProbMap(img image.Image) (prob []float32, w, h int, sx, sy float64, err error) {
	prob, h, w, sx, sy, err = e.det.ProbMap(img)
	return prob, w, h, sx, sy, err
}

func toCvQuad(pts [4]ocr.Point) [4]cv.Pt {
	var q [4]cv.Pt
	for i, p := range pts {
		q[i] = cv.Pt{X: p.X, Y: p.Y}
	}
	return q
}
