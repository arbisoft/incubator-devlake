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
	"net/url"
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
	defaultAcquireWait    = 5 * time.Second
	readerSlowThreshold   = 5 * time.Second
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
	dbUrl := cfg.GetString(lakeDbUrlKey)
	if dbUrl == "" {
		return nil, errors.Default.New("no database URL for insights queries")
	}
	db, err := runner.MakeDbConnection(dbUrl, &gorm.Config{
		SkipDefaultTransaction: true,
		Logger: gormLogger.New(logger, gormLogger.Config{
			SlowThreshold:             readerSlowThreshold,
			LogLevel:                  readerLogLevel(cfg),
			IgnoreRecordNotFoundError: true,
		}),
	})
	if err != nil {
		return nil, errors.Default.Wrap(redactDbUrl(err, dbUrl), "open the insights database connection")
	}
	pool, err := db.DB()
	if err != nil {
		return nil, errors.Default.Wrap(redactDbUrl(err, dbUrl), "open the insights database connection")
	}
	pool.SetMaxOpenConns(readerMaxOpenConns)
	pool.SetMaxIdleConns(readerMaxIdleConns)
	pool.SetConnMaxLifetime(readerConnLifetime)
	return db, nil
}

// TxLimits bounds a read-only transaction.
type TxLimits struct {
	Acquire   time.Duration // wait for a free connection
	Statement time.Duration // server-side statement limit
}

// ReadOnlyTx runs fn in a read-only transaction; the statement limit starts once a connection is held.
func ReadOnlyTx(ctx context.Context, reader *gorm.DB, limits TxLimits, fn func(tx *gorm.DB) error) errors.Error {
	pool, err := reader.DB()
	if err != nil {
		return errors.Default.Wrap(err, "get the insights connection pool")
	}
	acquireCtx, cancelAcquire := context.WithTimeout(ctx, limits.Acquire)
	conn, err := pool.Conn(acquireCtx)
	cancelAcquire()
	if err != nil {
		if ctx.Err() == nil && goerrors.Is(err, context.DeadlineExceeded) {
			return errors.Unavailable.New("the insights database is busy; try again shortly")
		}
		return mapReadError(err)
	}
	defer conn.Close()
	runCtx, cancel := context.WithTimeout(ctx, limits.Statement+statementSlack)
	defer cancel()
	sqlTx, err := conn.BeginTx(runCtx, &sql.TxOptions{ReadOnly: true})
	if err != nil {
		return mapReadError(err)
	}
	tx := reader.Session(&gorm.Session{NewDB: true, Context: runCtx})
	tx.Statement.ConnPool = sqlTx
	err = runInTx(tx, limits.Statement, fn)
	if err != nil {
		// the primary error wins over a failed rollback
		_ = sqlTx.Rollback()
		return mapReadError(err)
	}
	return mapReadError(sqlTx.Commit())
}

func runInTx(tx *gorm.DB, limit time.Duration, fn func(tx *gorm.DB) error) error {
	if tx.Dialector.Name() == mysqlDialect {
		if err := tx.Exec(fmt.Sprintf("SET SESSION max_execution_time = %d", limit.Milliseconds())).Error; err != nil {
			return err
		}
	}
	return fn(tx)
}

// redactDbUrl keeps the driver error but masks the URL password.
func redactDbUrl(err error, dbUrl string) error {
	parsed, parseErr := url.Parse(dbUrl)
	if parseErr != nil {
		return goerrors.New("the database URL is invalid")
	}
	if password, _ := parsed.User.Password(); password != "" {
		return goerrors.New(strings.ReplaceAll(err.Error(), password, "***"))
	}
	return err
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
