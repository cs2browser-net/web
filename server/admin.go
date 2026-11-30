package main

import (
	"context"
	"crypto/subtle"
	"encoding/json"
	"errors"
	"net/http"
	"strings"
	"uuid"

	"github.com/jackc/pgx/v5"
	"github.com/swiftly-headquarters/minato/server"
)

func registerAdmin(api *server.API, app *App) {
	api.AddScheme("admin", server.Scheme{
		Spec:      map[string]any{"type": "http", "scheme": "bearer"},
		Challenge: "Bearer",
		Verify: func(ctx context.Context, r *http.Request, _ []string) (context.Context, error) {
			got, ok := server.BearerToken(r)
			if app.adminPassword == "" || !ok || subtle.ConstantTimeCompare([]byte(got), []byte(app.adminPassword)) != 1 {
				return nil, errors.New("invalid admin password")
			}
			return ctx, nil
		},
	})
	admin := api.Group("/api/site/admin")
	admin.Security = server.Secured("admin")
	server.Get(admin, "/verify", func(context.Context, *struct{}) (*SuccessOutput, error) { return success(), nil },
		op("verify-admin", "Check the admin password"))
	server.Get(admin, "/tasks", app.listTasks, op("list-tasks", "Pending tasks"))
	server.Post(admin, "/tasks/{taskId}/approve", app.approveTask, op("approve-task", "Run a task"))
	server.Post(admin, "/tasks/{taskId}/reject", app.rejectTask, op("reject-task", "Reject a task"))
	server.Get(admin, "/servers", app.serverByAddress, op("get-server-by-address", "Look up a server by IP:PORT"))
	server.Post(admin, "/servers/{serverId}/recheck", app.setServerStatus(0), op("recheck-server", "Queue a server for a recheck"))
	server.Post(admin, "/servers/{serverId}/hide", app.setServerStatus(5), op("hide-server", "Hide a server"))
	server.Post(admin, "/servers/{serverId}/status", app.setServerStatus(-1), op("set-server-status", "Set a server's status"))
}

type TaskData struct {
	Servers     []string `json:"servers,omitempty" proto:"1"`
	ServerID    string   `json:"serverId,omitempty" proto:"2"`
	Reason      string   `json:"reason,omitempty" proto:"3"`
	Details     string   `json:"details,omitempty" proto:"4"`
	SubmittedBy string   `json:"submittedBy,omitempty" proto:"5"`
	Timestamp   string   `json:"timestamp,omitempty" proto:"6"`
}

type Task struct {
	ID           string   `json:"id" proto:"1"`
	TaskKind     int32    `json:"taskKind" proto:"2"`
	TaskData     TaskData `json:"taskData" proto:"3"`
	TaskExecuted int32    `json:"taskExecuted" proto:"4"`
}

type TasksOutput struct {
	Body struct {
		Tasks []Task `json:"tasks" proto:"1"`
	} `proto:"1"`
}

func (a *App) listTasks(ctx context.Context, _ *struct{}) (*TasksOutput, error) {
	rows, err := a.db.Query(ctx, `SELECT "ID", "TaskKind", "TaskData", "TaskExecuted" FROM "Tasks" WHERE "TaskExecuted" = 0 ORDER BY "ID" DESC`)
	if err != nil {
		return nil, err
	}
	out := &TasksOutput{}
	out.Body.Tasks = []Task{}
	for rows.Next() {
		var t Task
		var data []byte
		if err := rows.Scan(&t.ID, &t.TaskKind, &data, &t.TaskExecuted); err != nil {
			rows.Close()
			return nil, err
		}
		json.Unmarshal(data, &t.TaskData)
		out.Body.Tasks = append(out.Body.Tasks, t)
	}
	return out, rows.Err()
}

type TaskInput struct {
	TaskID string `path:"taskId" proto:"1"`
}

func (a *App) approveTask(ctx context.Context, in *TaskInput) (*SuccessOutput, error) {
	var t Task
	var data []byte
	err := a.db.QueryRow(ctx, `SELECT "TaskKind", "TaskData" FROM "Tasks" WHERE "ID" = $1`, in.TaskID).Scan(&t.TaskKind, &data)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, server.Error404("Task not found")
	}
	if err != nil {
		return nil, err
	}
	if err := json.Unmarshal(data, &t.TaskData); err != nil {
		return nil, err
	}
	err = pgx.BeginFunc(ctx, a.db, func(tx pgx.Tx) error {
		switch t.TaskKind {
		case 1:
			for _, addr := range t.TaskData.Servers {
				var id string
				var status int32
				err := tx.QueryRow(ctx, `SELECT "ID", "Status" FROM "Server" WHERE "Address" = $1`, addr).Scan(&id, &status)
				switch {
				case errors.Is(err, pgx.ErrNoRows):
					host, _, _ := strings.Cut(addr, ":")
					loc := a.geo.Locate(ctx, host)
					_, err = tx.Exec(ctx, `INSERT INTO "Server" ("ID", "Address", "Country", "Latitute", "Longitude", "Status") VALUES ($1, $2, $3, $4, $5, 0)`,
						uuid.New().String(), addr, loc.CountryCode, loc.Latitude, loc.Longitude)
				case err != nil:
				case status == 0 || status == 1 || status == 5 || status == 9:
				default:
					_, err = tx.Exec(ctx, `UPDATE "Server" SET "Status" = 0, "LastUpdated" = NULL WHERE "ID" = $1`, id)
				}
				if err != nil {
					return err
				}
			}
		case 2:
			if _, err := tx.Exec(ctx, `UPDATE "Server" SET "Status" = 5 WHERE "ID" = $1`, t.TaskData.ServerID); err != nil {
				return err
			}
		}
		_, err := tx.Exec(ctx, `UPDATE "Tasks" SET "TaskExecuted" = 1 WHERE "ID" = $1`, in.TaskID)
		return err
	})
	if err != nil {
		return nil, err
	}
	return success(), nil
}

func (a *App) rejectTask(ctx context.Context, in *TaskInput) (*SuccessOutput, error) {
	if _, err := a.db.Exec(ctx, `UPDATE "Tasks" SET "TaskExecuted" = 2 WHERE "ID" = $1`, in.TaskID); err != nil {
		return nil, err
	}
	return success(), nil
}

type ServerByAddressInput struct {
	Address string `query:"address" required:"true" proto:"1"`
}

type AdminServer struct {
	Server     Server      `json:"Server" proto:"1"`
	ServerData *ServerData `json:"ServerData,omitempty" proto:"2"`
}

type AdminServerOutput struct {
	Body *AdminServer `proto:"1"`
}

func (a *App) serverByAddress(ctx context.Context, in *ServerByAddressInput) (*AdminServerOutput, error) {
	out := &AdminServerOutput{Body: &AdminServer{}}
	var d struct {
		ServerID, Hostname, Map, Version, Tags *string
		MaxPlayers, PlayersCount, BotsCount    *int32
		Secure                                 *bool
	}
	err := a.db.QueryRow(ctx, `SELECT `+serverCols+`, sd."ServerID", sd."Hostname", sd."Map", sd."MaxPlayers", sd."PlayersCount", sd."BotsCount", sd."Version", sd."Secure", sd."Tags"
		FROM "Server" s LEFT JOIN "ServerData" sd ON s."ID" = sd."ServerID" WHERE s."Address" = $1 LIMIT 1`, in.Address).Scan(
		append(scanServer(&out.Body.Server), &d.ServerID, &d.Hostname, &d.Map, &d.MaxPlayers, &d.PlayersCount, &d.BotsCount, &d.Version, &d.Secure, &d.Tags)...)
	if errors.Is(err, pgx.ErrNoRows) {
		return &AdminServerOutput{}, nil
	}
	if err != nil {
		return nil, err
	}
	if d.ServerID != nil {
		out.Body.ServerData = &ServerData{*d.ServerID, *d.Hostname, *d.Map, *d.MaxPlayers, *d.PlayersCount, *d.BotsCount, *d.Version, *d.Secure, *d.Tags}
	}
	return out, nil
}

type ServerStatusInput struct {
	ServerID string `path:"serverId" proto:"1"`
	Body     *struct {
		Status int32 `json:"status" minimum:"0" maximum:"9" proto:"1"`
	} `proto:"2"`
}

func (a *App) setServerStatus(fixed int32) func(context.Context, *ServerStatusInput) (*SuccessOutput, error) {
	return func(ctx context.Context, in *ServerStatusInput) (*SuccessOutput, error) {
		status := fixed
		if status < 0 {
			if in.Body == nil {
				return nil, server.Error422("validation failed", &server.ErrorDetail{Location: "body", Message: "required"})
			}
			status = in.Body.Status
		}
		if _, err := a.db.Exec(ctx, `UPDATE "Server" SET "Status" = $1, "LastUpdated" = NULL WHERE "ID" = $2`, status, in.ServerID); err != nil {
			return nil, err
		}
		return success(), nil
	}
}
