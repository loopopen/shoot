package model

// TaskStatus is the lifecycle state of a task.
type TaskStatus int32

const (
	TaskStatusUnknow  TaskStatus = iota // Unknown or unspecified.
	TaskStatusPending                   // Waiting to be processed.
	TaskStatusRunning                   // Currently being processed.
	TaskStatusDone                      // Processing completed successfully.
)

// Task is the response model returned by the example API.
type Task struct {
	ID     int        `json:"id" example:"1"`
	Title  string     `json:"title" example:"Generate Swagger docs"`
	Status TaskStatus `json:"status"`
}

// CreateTaskRequest is the JSON request body used to create a task.
type CreateTaskRequest struct {
	Status TaskStatus `json:"status" validate:"required"`
}

// ErrorResponse is returned when a request parameter is invalid.
type ErrorResponse struct {
	Error string `json:"error" example:"invalid TaskStatus: stopped"`
}
