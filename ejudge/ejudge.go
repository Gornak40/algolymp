package ejudge

import (
	"context"
	"errors"
	"fmt"
	"net"
	"net/http"
	"net/http/cookiejar"
	"net/url"
	"os"
	"path"
	"regexp"
	"strconv"

	"github.com/Gornak40/algolymp/polygon"
	"github.com/PuerkitoBio/goquery"
	"github.com/sirupsen/logrus"
)

const BadSID = "0000000000000000"

const (
	newMaster    = "new-master"
	serveControl = "serve-control"
)

var (
	ErrParseMasterSID  = errors.New("can't parse master SID")
	ErrBadStatusCode   = errors.New("bad status code")
	ErrBadFilter       = errors.New("bad filter expression")
	ErrUnknownLanguage = errors.New("unknown language")
	ErrUnknownVerdict  = errors.New("unknown verdict")
)

//nolint:gochecknoglobals,mnd // ejudge constants
var Verdicts = map[string]int{
	"OK":      0,
	"IG":      9,
	"DQ":      10,
	"SV":      14,
	"PR":      16,
	"RJ":      17,
	"SM":      23,
	"rejudge": 99,
}

//nolint:gochecknoglobals,mnd // ejudge constants
var Languages = map[string]int{
	".pas":  1,
	".c":    3, // C lang is rarely enabled
	".cpp":  3,
	".java": 18,
	".py":   23,
}

type Config struct {
	URL       string `json:"url"`
	Login     string `json:"login"`
	Password  string `json:"password"`
	JudgesDir string `json:"judgesDir"`
	Secret1   string `json:"secret1"`
	UPrinter  string `json:"uprinter"`
}

type Ejudge struct {
	cfg    *Config
	client *http.Client
}

func NewEjudge(cfg *Config) *Ejudge {
	logrus.WithField("url", cfg.URL).Info("init ejudge engine")
	jar, _ := cookiejar.New(nil)
	trans := &http.Transport{
		DialContext: func(_ context.Context, _, addr string) (net.Conn, error) {
			return net.Dial("tcp4", addr) //nolint:noctx
		},
	}

	return &Ejudge{
		cfg: cfg,
		client: &http.Client{
			Jar:       jar,
			Transport: trans,
		},
	}
}

func (ej *Ejudge) Login() (string, error) {
	req, _, err := ej.postRequest(serveControl, url.Values{
		"login":    {ej.cfg.Login},
		"password": {ej.cfg.Password},
	})
	if err != nil {
		return BadSID, err
	}
	sid := req.URL.Query().Get("SID")
	if sid == "" {
		return BadSID, err
	}
	logrus.WithField("SID", sid).Info("success login")

	return sid, nil
}

// not sure it's working.
func (ej *Ejudge) Logout(sid string) error {
	_, _, err := ej.postRequest(serveControl, url.Values{
		"SID":    {sid},
		"action": {"55"},
	})
	if err != nil {
		return err
	}
	logrus.WithField("SID", sid).Info("success logout")

	return nil
}

func (ej *Ejudge) Lock(sid string, cid int) error {
	logrus.WithFields(logrus.Fields{"CID": cid, "SID": sid}).
		Info("lock contest for editing")
	_, _, err := ej.postRequest(serveControl, url.Values{
		"contest_id": {strconv.Itoa(cid)},
		"SID":        {sid},
		"action":     {"276"},
	})

	return err
}

func (ej *Ejudge) UpdateFromPolygon(sid string, cid int, polygon polygon.Config, _ bool) error {
	logrus.WithFields(logrus.Fields{"SID": sid}).Info("update from polygon")
	_, _, err := ej.postRequest(serveControl, url.Values{
		"SID":                    {sid},
		"contest_mode":           {"1"},
		"contest_id":             {strconv.Itoa(cid)},
		"enable_api":             {"1"},
		"polygon_key":            {polygon.APIKey},
		"polygon_secret":         {polygon.APISecret},
		"polygon_url":            {polygon.URL},
		"fetch_latest_available": {"1"},
		"ignore_solutions":       {"1"},
		"ignore_main_solution":   {"1"},
		"enable_rss_limit":       {"1"},
		"action":                 {"249"},
	})

	return err
}

func (ej *Ejudge) Commit(sid string) error {
	logrus.WithFields(logrus.Fields{"SID": sid}).Info("commit changes")
	_, doc, err := ej.postRequest(serveControl, url.Values{
		"SID":    {sid},
		"action": {"303"},
	})
	if err != nil {
		return err
	}
	status := doc.Find("h2").First().Text()
	logrus.WithFields(logrus.Fields{"SID": sid}).Infof("ejudge answer %q", status)

	return nil
}

func (ej *Ejudge) ChangeRunStatus(csid string, runID int, status string) error {
	idx, ok := Verdicts[status]
	if !ok {
		return fmt.Errorf("%w: %s", ErrUnknownVerdict, status)
	}
	_, _, err := ej.postRequest(newMaster, url.Values{
		"SID":    {csid},
		"action": {"67"},
		"run_id": {strconv.Itoa(runID)},
		"status": {strconv.Itoa(idx)},
	})
	if err != nil {
		return err
	}
	logrus.WithFields(logrus.Fields{"CSID": csid, "run": runID, "status": idx}).
		Info("success set status")

	return nil
}

func (ej *Ejudge) SubmitProblem(csid string, pID int, fname string) error {
	ext := path.Ext(fname)
	lid, ok := Languages[ext]
	if !ok {
		return fmt.Errorf("%w: %s", ErrUnknownLanguage, ext)
	}
	body, err := os.ReadFile(fname)
	if err != nil {
		return err
	}
	_, _, err = ej.postRequest(newMaster, url.Values{
		"SID":       {csid},
		"problem":   {strconv.Itoa(pID)},
		"action":    {"40"},
		"eoln_type": {"1"},
		"text_form": {string(body)},
		"lang_id":   {strconv.Itoa(lid)},
	})
	if err != nil {
		return err
	}
	logrus.WithFields(logrus.Fields{
		"CSID":    csid,
		"lang_id": lid,
		"pID":     pID,
		"fname":   fname,
	}).Info("success send solution")

	return nil
}

func (ej *Ejudge) CheckContest(sid string, cid int, verbose bool) error {
	logrus.WithFields(logrus.Fields{"CID": cid, "SID": sid}).
		Info("check contest settings, wait please")
	_, doc, err := ej.postRequest(serveControl, url.Values{
		"contest_id": {strconv.Itoa(cid)},
		"SID":        {sid},
		"action":     {"262"},
	})
	if err != nil {
		return err
	}
	if verbose {
		logrus.Info(doc.Find("font").Text())
	}
	status := doc.Find("h2").First().Text()
	logrus.WithFields(logrus.Fields{"CID": cid, "SID": sid}).
		Infof("ejudge answer %q", status)

	return nil
}

func (ej *Ejudge) MasterLogin(sid string, cid int) (string, error) {
	req, _, err := ej.postRequest(newMaster, url.Values{
		"contest_id": {strconv.Itoa(cid)},
		"SID":        {sid},
		"action":     {"3"},
	})
	if err != nil {
		return "", err
	}
	csid := req.URL.Query().Get("SID")
	if csid == "" {
		return "", ErrParseMasterSID
	}
	logrus.WithFields(logrus.Fields{"CID": cid, "CSID": csid, "SID": sid}).
		Info("success master login")

	return csid, nil
}

func (ej *Ejudge) FilterRuns(csid string, filter string, count int) ([]int, error) {
	_, doc, err := ej.postRequest(newMaster, url.Values{
		"SID":              {csid},
		"filter_view":      {"1"},
		"filter_expr":      {filter},
		"filter_first_run": {"-1"},
		"filter_last_run":  {strconv.Itoa(-count)},
	})
	if err != nil {
		return nil, err
	}
	ejErr := doc.Find("#container > pre")
	if ejErr.Text() != "" {
		return nil, fmt.Errorf("%w: %s", ErrBadFilter, ejErr.Text())
	}
	res := doc.Find("#container > table:nth-child(18) > tbody > tr > td:nth-child(1)")
	digits := regexp.MustCompile("[^0-9]+")
	runsStr := res.Map(func(_ int, s *goquery.Selection) string {
		return digits.ReplaceAllString(s.Text(), "")
	})
	runs := make([]int, 0, len(runsStr))
	for _, s := range runsStr {
		run, err := strconv.Atoi(s)
		if err != nil {
			return nil, err
		}
		runs = append(runs, run)
	}
	logrus.WithFields(logrus.Fields{"CSID": csid, "count": len(runs)}).
		Info("success filter runs")

	return runs, nil
}

func (ej *Ejudge) ReloadConfig(csid string) error {
	_, _, err := ej.postRequest(newMaster, url.Values{
		"SID":    {csid},
		"action": {"62"},
	})
	if err != nil {
		return err
	}
	logrus.WithFields(logrus.Fields{"CSID": csid}).Info("success reload config")

	return nil
}

func (ej *Ejudge) CreateContest(sid string, cid int, tid int) error {
	logrus.WithFields(logrus.Fields{"CID": cid, "TID": tid, "SID": sid}).Info("create contest")
	_, doc, err := ej.postRequest(serveControl, url.Values{
		"contest_id": {strconv.Itoa(cid)},
		"SID":        {sid},
		"num_mode":   {"1"},
		"action":     {"259"},
		"templ_mode": {"1"},
		"templ_id":   {strconv.Itoa(tid)},
	})
	if err != nil {
		return err
	}
	status := doc.Find("h2").First().Text()
	if status == "" {
		status = "OK"
	}
	logrus.WithFields(logrus.Fields{"CID": cid, "TID": tid, "SID": sid}).
		Infof("ejudge answer %q", status)

	return nil
}

func (ej *Ejudge) MakeInvisible(sid string, cid int) error {
	logrus.WithFields(logrus.Fields{"CID": cid, "SID": sid}).Info("make invisible")
	_, _, err := ej.postRequest(serveControl, url.Values{
		"contest_id": {strconv.Itoa(cid)},
		"SID":        {sid},
		"action":     {"6"},
	})

	return err
}

func (ej *Ejudge) MakeVisible(sid string, cid int) error {
	logrus.WithFields(logrus.Fields{"CID": cid, "SID": sid}).Info("make visible")
	_, _, err := ej.postRequest(serveControl, url.Values{
		"contest_id": {strconv.Itoa(cid)},
		"SID":        {sid},
		"action":     {"7"},
	})

	return err
}

func (ej *Ejudge) SendRunComment(csid string, runID int, comment string) error {
	logrus.WithFields(logrus.Fields{
		"CSID": csid, "run": runID, "comment": comment,
	}).Info("send run comment")
	_, _, err := ej.postRequest(newMaster, url.Values{
		"SID":      {csid},
		"action":   {"64"},
		"run_id":   {strconv.Itoa(runID)},
		"msg_text": {comment},
	})

	return err
}

func (ej *Ejudge) postRequest(method string, params url.Values) (*http.Request, *goquery.Document, error) {
	url, err := url.JoinPath(ej.cfg.URL, method)
	if err != nil {
		return nil, nil, err
	}
	logrus.WithField("url", url).Debug("post query")
	resp, err := ej.client.PostForm(url, params) //nolint:noctx  // don't need context here.
	if err != nil {
		return nil, nil, err
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return nil, nil, fmt.Errorf("%w: %d", ErrBadStatusCode, resp.StatusCode)
	}
	doc, err := goquery.NewDocumentFromReader(resp.Body)
	if err != nil {
		return nil, nil, err
	}

	return resp.Request, doc, nil
}
