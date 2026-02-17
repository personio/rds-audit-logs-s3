package parser

import (
	"bufio"
	"bytes"
	"fmt"
	"io"
	"strconv"
	"strings"
	"time"

	"rdsauditlogss3/internal/entity"
)

const maxScannerBufferSize = 1024 * 1024 // 1MB

type AuditLogParser struct {
}

func NewAuditLogParser() *AuditLogParser {
	return &AuditLogParser{}
}

func (p *AuditLogParser) ParseEntries(data io.Reader, logFileTimestamp int64) ([]*entity.LogEntry, error) {
	var entries []*entity.LogEntry
	var currentEntry *entity.LogEntry

	scanner := bufio.NewScanner(data)
	scanner.Buffer(make([]byte, maxScannerBufferSize), maxScannerBufferSize)

	for scanner.Scan() {
		txt := scanner.Text()
		if txt == "" {
			continue
		}

		record := strings.Split(txt, ",")

		if len(record) < 2 {
			return nil, fmt.Errorf("could not parse data")
		}

		ts, err := parseTimestamp(record[0])
		if err != nil {
			return nil, fmt.Errorf("could not parse time: %w", err)
		}

		newTS := entity.LogEntryTimestamp{
			Year:  ts.Year(),
			Month: int(ts.Month()),
			Day:   ts.Day(),
			Hour:  ts.Hour(),
		}

		if currentEntry != nil && currentEntry.Timestamp != newTS {
			entries = append(entries, currentEntry)
			currentEntry = nil
		}

		if currentEntry == nil {
			currentEntry = &entity.LogEntry{
				Timestamp:        newTS,
				LogLine:          new(bytes.Buffer),
				LogFileTimestamp: logFileTimestamp,
			}
		}

		currentEntry.LogLine.WriteString(txt)
		currentEntry.LogLine.WriteString("\n")
	}

	if currentEntry != nil {
		entries = append(entries, currentEntry)
	}

	return entries, nil
}

// parseTimestamp parses a timestamp from an audit log record.
// It supports two formats:
// - MariaDB/MySQL RDS: "20060102 15:04:05" (time.Parse layout)
// - Aurora MySQL: UNIX timestamp in microseconds (e.g., "1720639525123456")
func parseTimestamp(raw string) (time.Time, error) {
	if us, err := strconv.ParseInt(raw, 10, 64); err == nil {
		seconds := us / 1_000_000
		microseconds := us % 1_000_000
		return time.Unix(seconds, microseconds*1000).UTC(), nil
	}

	return time.Parse("20060102 15:04:05", raw)
}
