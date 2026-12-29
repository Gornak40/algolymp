package main

import (
	"errors"
	"fmt"
	"io"
	"os"
	"sort"

	"github.com/Gornak40/algolymp/config"
	"github.com/Gornak40/algolymp/ejudge"
	"github.com/akamensky/argparse"
	"github.com/sirupsen/logrus"
)

const submitVer = "submit"

func main() {
	verdicts := make([]string, 0, len(ejudge.Verdicts)+1)
	for v := range ejudge.Verdicts {
		verdicts = append(verdicts, v)
	}
	verdicts = append(verdicts, submitVer)
	sort.Strings(verdicts)

	parser := argparse.NewParser("ripper", "Change Ejudge runs status or submit solutions (stdin input).")
	cID := parser.Int("i", "cid", &argparse.Options{
		Required: true,
		Help:     "Ejudge contest ID",
	})
	status := parser.Selector("s", "status", verdicts, &argparse.Options{
		Required: true,
		Help:     "New runs status",
	})
	comment := parser.String("c", "comment", &argparse.Options{
		Required: false,
		Help:     "Send run comment",
	})
	pID := parser.Int("p", "pid", &argparse.Options{
		Required: false,
		Help:     "Ejudge problem ID (for submit only)",
	})
	if err := parser.Parse(os.Args); err != nil {
		logrus.WithError(err).Fatal("bad arguments")
	}

	cfg := config.NewConfig()
	ejClient := ejudge.NewEjudge(&cfg.Ejudge)

	sid, err := ejClient.Login()
	if err != nil {
		logrus.WithError(err).Fatal("login failed")
	}

	csid, err := ejClient.MasterLogin(sid, *cID)
	if err != nil {
		logrus.WithError(err).Fatal("master login failed")
	}

	if *status == submitVer {
		if err := resolveSubmit(ejClient, csid, *pID); err != nil {
			logrus.WithError(err).Fatal("failed to submit solutions")
		}
	} else {
		if err := resolveStatus(ejClient, csid, *status, *comment); err != nil {
			logrus.WithError(err).Fatal("failed to change runs status")
		}
	}

	if err := ejClient.Logout(sid); err != nil {
		logrus.WithError(err).Fatal("logout failed")
	}
}

func resolveStatus(ejClient *ejudge.Ejudge, csid, status, comment string) error {
	logrus.Info("waiting for run ids input...")
	for {
		var runID int
		_, err := fmt.Scanf("%d", &runID)
		if errors.Is(err, io.EOF) {
			break
		}
		if err != nil {
			return err
		}
		if err := ejClient.ChangeRunStatus(csid, runID, status); err != nil {
			return err
		}
		if comment != "" {
			if err := ejClient.SendRunComment(csid, runID, comment); err != nil {
				return err
			}
		}
	}

	return nil
}

func resolveSubmit(ejClient *ejudge.Ejudge, csid string, pID int) error {
	logrus.WithField("pID", pID).Info("waiting for solution names input...")
	for {
		var fname string
		_, err := fmt.Scan(&fname)
		if errors.Is(err, io.EOF) {
			break
		}
		if err != nil {
			return err
		}
		err = ejClient.SubmitProblem(csid, pID, fname)
		if errors.Is(err, ejudge.ErrUnknownLanguage) {
			logrus.WithError(err).WithField("name", fname).Warn("unknown language")

			continue
		}
		if err != nil {
			return err
		}
	}

	return nil
}
