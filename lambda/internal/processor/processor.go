package processor

import (
	"context"
	"fmt"

	"github.com/sirupsen/logrus"
	"rdsauditlogss3/internal/database"
	"rdsauditlogss3/internal/entity"
	"rdsauditlogss3/internal/logcollector"
	"rdsauditlogss3/internal/parser"
	"rdsauditlogss3/internal/s3writer"
)

type Processor struct {
	database              database.Database
	logcollector          logcollector.LogCollector
	s3Writer              s3writer.Writer
	parser                parser.Parser
	rdsInstanceIdentifier string
}

func NewProcessor(db database.Database, lc logcollector.LogCollector, w s3writer.Writer, p parser.Parser, rdsInstanceIdentifier string) *Processor {
	return &Processor{
		database:              db,
		logcollector:          lc,
		s3Writer:              w,
		parser:                p,
		rdsInstanceIdentifier: rdsInstanceIdentifier,
	}
}

func (p *Processor) Process(ctx context.Context) error {
	// Validate RDS instance
	err := p.logcollector.ValidateAndPrepareRDSInstance()
	if err != nil {
		return fmt.Errorf("error validating RDS instance: %w", err)
	}

	// Get current checkpoint from database
	id := fmt.Sprintf("%s:%s", p.rdsInstanceIdentifier, "audit")
	checkpointRecord, err := p.database.GetCheckpoint(id)
	if err != nil {
		return fmt.Errorf("could not get marker: %w", err)
	}

	currentLogFileTimestamp := int64(0)
	if checkpointRecord != nil {
		currentLogFileTimestamp = checkpointRecord.LogFileTimestamp
	}

	processedLogFiles := 0

	for {
		select {
		case <-ctx.Done():
			return ctx.Err()
		default:
		}

		logLines, ok, logFileTimestamp, err := p.logcollector.GetLogs(currentLogFileTimestamp)
		if err != nil {
			return fmt.Errorf("could not start logcollector: %w", err)
		}
		if !ok {
			// No more logs available
			break
		}

		currentLogFileTimestamp = logFileTimestamp

		logEntries, err := p.parser.ParseEntries(logLines, currentLogFileTimestamp)
		if err != nil {
			logrus.WithFields(logrus.Fields{"err": err}).Warn("Could not parse entries")
			return fmt.Errorf("could not parse entries: %w", err)
		}

		for _, entry := range logEntries {
			processedLogFiles++

			err := p.s3Writer.WriteLogEntry(*entry)
			if err != nil {
				logrus.WithError(err).Warn("Could not write log entry")
				return fmt.Errorf("could not write log entry: %w", err)
			}
		}

		logrus.WithField("logfile_timestamp", currentLogFileTimestamp).Info("StoreCheckpoint")
		err = p.database.StoreCheckpoint(&entity.CheckpointRecord{
			LogFileTimestamp: currentLogFileTimestamp,
			Id:               id,
		})
		if err != nil {
			return fmt.Errorf("could not save marker: %w", err)
		}
	}

	logrus.WithFields(logrus.Fields{"processed_log_files": processedLogFiles}).Info("Processing logs is finished")

	return nil
}
