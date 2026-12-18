/*
Copyright 2021 Spectro Cloud

Licensed under the Apache License, Version 2.0 (the "License");
you may not use this file except in compliance with the License.
You may obtain a copy of the License at

    http://www.apache.org/licenses/LICENSE-2.0

Unless required by applicable law or agreed to in writing, software
distributed under the License is distributed on an "AS IS" BASIS,
WITHOUT WARRANTIES OR CONDITIONS OF ANY KIND, either express or implied.
See the License for the specific language governing permissions and
limitations under the License.
*/

package maasclient

import (
	"errors"
	"strconv"
)

// StatusError is returned when MAAS answers with a non-success HTTP status.
// Its message keeps the historical "status: <code>, message: <body>" format,
// so callers that match on the string keep working.
type StatusError struct {
	StatusCode int
	Body       string
}

func (e *StatusError) Error() string {
	return "status: " + strconv.Itoa(e.StatusCode) + ", message: " + e.Body
}

// HTTPStatus returns the MAAS HTTP status carried by err, if any. Use it to tell
// a MAAS reply (for example 503 from a refresh that could not reach the host)
// from a transport failure, which has no status.
func HTTPStatus(err error) (int, bool) {
	var se *StatusError
	if errors.As(err, &se) {
		return se.StatusCode, true
	}
	return 0, false
}
