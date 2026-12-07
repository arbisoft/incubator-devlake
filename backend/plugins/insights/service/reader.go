/*
Licensed to the Apache Software Foundation (ASF) under one or more
contributor license agreements.  See the NOTICE file distributed with
this work for additional information regarding copyright ownership.
The ASF licenses this file to You under the Apache License, Version 2.0
(the "License"); you may not use this file except in compliance with
the License.  You may obtain a copy of the License at

    http://www.apache.org/licenses/LICENSE-2.0

Unless required by applicable law or agreed to in writing, software
distributed under the License is distributed on an "AS IS" BASIS,
WITHOUT WARRANTIES OR CONDITIONS OF ANY KIND, either express or implied.
See the License for the specific language governing permissions and
limitations under the License.
*/

package service

import (
	"context"
	"database/sql"
	goerrors "errors"
	"fmt"
	"strings"
	"time"

	"github.com/apache/incubator-devlake/core/config"
	"github.com/apache/incubator-devlake/core/errors"
	"github.com/apache/incubator-devlake/core/log"
	"github.com/apache/incubator-devlake/core/runner"
	"github.com/go-sql-driver/mysql"
	"gorm.io/gorm"
	gormLogger "gorm.io/gorm/logger"
)

const (
	readerMaxOpenConns = 10
	readerMaxIdleConns = 2
	readerConnLifetime = time.Hour

	mysqlDialect          = "mysql"
	mysqlMaxExecTimeError = 3024
	statementSlack        = 2 * time.Second
	insightsDbUrlKey      = "INSIGHTS_DB_URL"
	lakeDbUrlKey          = "DB_URL"
)

func readerLogLevel(cfg config.ConfigReader) gormLogger.LogLevel {
	switch strings.ToLower(cfg.GetString("DB_LOGGING_LEVEL")) {
	case "silent":
		return gormLogger.Silent
	case "warn":
		return gormLogger.Warn
	case "info":
		return gormLogger.Info
	}
	return gormLogger.Error
}

// OpenReader opens the pool registered queries run on.
func OpenReader(cfg config.ConfigReader, logger log.Logger) (*gorm.DB, errors.Error) {
	url := cfg.GetString(insightsDbUrlKey)
	if url == "" {
		url = cfg.GetString(lakeDbUrlKey)
	}
	if url == "" {
		return nil, errors.Default.New("no database URL for insights queries")
	}
	db, err := runner.MakeDbConnection(url, &gorm.Config{
		SkipDefaultTransaction: true,
		Logger: gormLogger.New(logger, gormLogger.Config{
			SlowThreshold:             defaultTimeout,
			LogLevel:                  readerLogLevel(cfg),
			IgnoreRecordNotFoundError: true,
		}),
	})
	if err != nil {
		return nil, errors.Default.New("open the insights database connection")
	}
	pool, err := db.DB()
	if err != nil {
		return nil, errors.Default.New("open the insights database connection")
	}
	pool.SetMaxOpenConns(readerMaxOpenConns)
	pool.SetMaxIdleConns(readerMaxIdleConns)
	pool.SetConnMaxLifetime(readerConnLifetime)
	return db, nil
}

// ReadOnlyTx runs fn in a read-only transaction with a statement time limit.
func ReadOnlyTx(ctx context.Context, reader *gorm.DB, limit time.Duration, fn func(tx *gorm.DB) error) errors.Error {
	ctx, cancel := context.WithTimeout(ctx, limit+statementSlack)
	defer cancel()
	err := reader.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		if tx.Dialector.Name() == mysqlDialect {
			if execErr := tx.Exec(fmt.Sprintf("SET SESSION max_execution_time = %d", limit.Milliseconds())).Error; execErr != nil {
				return execErr
			}
		}
		return fn(tx)
	}, &sql.TxOptions{ReadOnly: true})
	return mapReadError(err)
}

func mapReadError(err error) errors.Error {
	if err == nil {
		return nil
	}
	var mysqlErr *mysql.MySQLError
	if goerrors.Is(err, context.DeadlineExceeded) || (goerrors.As(err, &mysqlErr) && mysqlErr.Number == mysqlMaxExecTimeError) {
		return errors.Timeout.New("the query took too long; narrow the time range or select fewer projects")
	}
	if typed, ok := err.(errors.Error); ok {
		return typed
	}
	return errors.Default.Wrap(err, "run read-only insights statement")
}
