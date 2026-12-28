package wooda

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"

	"github.com/Gornak40/algolymp/polygon"
	"github.com/sirupsen/logrus"
)

const (
	ModeTest                      = "test"
	ModeTags                      = "tags"
	ModeValidator                 = "val"
	ModeChecker                   = "check"
	ModeInteractor                = "inter"
	ModeSolutionMain              = "main"
	ModeSolutionCorrect           = "ok"
	ModeSolutionIncorrect         = "incor"
	ModeSolutionWrongAnswer       = "wa"
	ModeSolutionTimeLimit         = "tl"
	ModeSolutionTLorOK            = "tlok"
	ModeSolutionTLorML            = "tlml"
	ModeSolutionMemoryLimit       = "ml"
	ModeSolutionPresentationError = "pe"
	ModeSolutionSkip              = "skip"
	ModeSample                    = "sample"
	ModeImage                     = "image" // statement resource
	ModeFile                      = "file"
)

var (
	ErrUnknownMode = errors.New("unknown wooda mode")
)

type Wooda struct {
	client  *polygon.Polygon
	pID     int
	mode    string
	testIDs map[int]struct{}
	testMex int
}

func NewWooda(pClient *polygon.Polygon, pID int, mode string) *Wooda {
	return &Wooda{
		client:  pClient,
		pID:     pID,
		mode:    mode,
		testIDs: make(map[int]struct{}),
		testMex: 1,
	}
}

func solutionTag(mode string) polygon.SolutionTag {
	switch mode {
	case ModeSolutionMain:
		return polygon.TagMain
	case ModeSolutionCorrect:
		return polygon.TagCorrect
	case ModeSolutionIncorrect:
		return polygon.TagIncorrect
	case ModeSolutionWrongAnswer:
		return polygon.TagWrongAnswer
	case ModeSolutionTimeLimit:
		return polygon.TagTimeLimit
	case ModeSolutionTLorOK:
		return polygon.TagTLorOK
	case ModeSolutionTLorML:
		return polygon.TagTLorML
	case ModeSolutionMemoryLimit:
		return polygon.TagMemoryLimit
	case ModeSolutionPresentationError:
		return polygon.TagPresentationError
	case ModeSolutionSkip:
		return polygon.TagDoNotRun
	default:
		return ""
	}
}

func (w *Wooda) Resolve(path string) error {
	logrus.WithFields(logrus.Fields{"mode": w.mode, "path": path}).Info("resolve file")
	data, err := os.ReadFile(path)
	if err != nil {
		return err
	}
	file := string(data)
	if tag := solutionTag(w.mode); tag != "" {
		return w.resolveSolution(path, file, tag)
	}
	switch w.mode {
	case ModeTest:
		return w.resolveTest(path, file, false)
	case ModeTags:
		return w.resolveTags(file)
	case ModeValidator:
		return w.resolveValidator(path, file)
	case ModeChecker:
		return w.resolveChecker(path, file)
	case ModeInteractor:
		return w.resolveInteractor(path, file)
	case ModeSample:
		return w.resolveTest(path, file, true)
	case ModeImage:
		return w.resolveImage(path, file)
	case ModeFile:
		return w.resolveFile(path, file)
	default:
		return fmt.Errorf("%w: %s", ErrUnknownMode, w.mode)
	}
}

func (w *Wooda) initTMode() error {
	ansT, err := w.client.GetTests(w.pID)
	if err != nil {
		return err
	}
	for _, t := range ansT {
		w.testIDs[t.Index] = struct{}{}
	}
	w.updateMex()

	return nil
}

func (w *Wooda) updateMex() {
	for {
		if _, ok := w.testIDs[w.testMex]; !ok {
			break
		}
		w.testMex++
	}
}

func (w *Wooda) resolveTest(path, data string, sample bool) error {
	if len(w.testIDs) == 0 { // initial request for append
		if err := w.initTMode(); err != nil {
			return err
		}
	}
	tr := polygon.NewTestRequest(w.pID, w.testMex).
		Input(data).
		Description(fmt.Sprintf("File \"%s\"", filepath.Base(path))).
		UseInStatements(sample)
	if err := w.client.SaveTest(tr); err != nil {
		return err
	}
	w.testIDs[w.testMex] = struct{}{}
	w.updateMex()

	return nil
}

func (w *Wooda) resolveTags(data string) error {
	tags := strings.Join(strings.Split(data, "\n"), ",")

	return w.client.SaveTags(w.pID, tags)
}

func (w *Wooda) resolveValidator(path, data string) error {
	name := filepath.Base(path)
	fr := polygon.NewFileRequest(w.pID, polygon.TypeSource, name, data)
	if err := w.client.SaveFile(fr); err != nil {
		return err
	}

	return w.client.SetValidator(w.pID, name)
}

// TODO: support standard checkers.
func (w *Wooda) resolveChecker(path, data string) error {
	name := filepath.Base(path)
	fr := polygon.NewFileRequest(w.pID, polygon.TypeSource, name, data)
	if err := w.client.SaveFile(fr); err != nil {
		return err
	}

	return w.client.SetChecker(w.pID, name)
}

func (w *Wooda) resolveInteractor(path, data string) error {
	pr := polygon.NewProblemRequest(w.pID).Interactive(true)
	if err := w.client.UpdateInfo(pr); err != nil {
		return err
	}

	name := filepath.Base(path)
	fr := polygon.NewFileRequest(w.pID, polygon.TypeSource, name, data)
	if err := w.client.SaveFile(fr); err != nil {
		return err
	}

	return w.client.SetInteractor(w.pID, name)
}

func (w *Wooda) resolveSolution(path, data string, tag polygon.SolutionTag) error {
	sr := polygon.NewSolutionRequest(w.pID, filepath.Base(path), data, tag)

	return w.client.SaveSolution(sr)
}

func (w *Wooda) resolveImage(path, data string) error {
	return w.client.SaveStatementResource(w.pID, filepath.Base(path), data)
}

func (w *Wooda) resolveFile(path, data string) error {
	name := filepath.Base(path)
	fr := polygon.NewFileRequest(w.pID, polygon.TypeResource, name, data)

	return w.client.SaveFile(fr)
}
