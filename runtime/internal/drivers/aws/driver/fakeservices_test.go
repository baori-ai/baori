package driver_test

import (
	"maps"
	"net/http"
	"slices"
	"strconv"
	"strings"
)

func last(r *http.Request, back int) string {
	parts := strings.Split(strings.Trim(r.URL.Path, "/"), "/")
	return parts[len(parts)-1-back]
}

func tagsFrom(raw any) map[string]string {
	tags := map[string]string{}
	switch held := raw.(type) {
	case map[string]any:
		for key, value := range held {
			tags[key], _ = value.(string)
		}
	case []any:
		for _, one := range held {
			pair, _ := one.(map[string]any)
			key, _ := pair["Key"].(string)
			tags[key], _ = pair["Value"].(string)
		}
	}
	return tags
}

func (f *fakeAWS) lambda(operation string, r *http.Request, in map[string]any, _ []byte) (int, any, bool) {
	switch operation {
	case "POST 2015-03-31 functions":
		name, _ := in["FunctionName"].(string)
		if _, there := f.functions[name]; there {
			return http.StatusConflict, errorCode("ResourceConflictException"), true
		}
		f.functions[name] = &function{config: in, image: in["Code"].(map[string]any)["ImageUri"].(string)}
		f.tagged["arn:aws:lambda:eu-west-1:123456789012:function:"+name] = tagsFrom(in["Tags"])
		return http.StatusCreated, map[string]any{}, true
	case "GET 2015-03-31 functions":
		held, there := f.functions[last(r, 0)]
		if !there {
			return http.StatusNotFound, errorCode("ResourceNotFoundException"), true
		}
		return http.StatusOK, map[string]any{"Configuration": map[string]any{
			"FunctionArn": "arn:fn:" + last(r, 0), "State": "Active", "LastUpdateStatus": "Successful",
			"MemorySize": held.config["MemorySize"], "VpcConfig": held.config["VpcConfig"], "PackageType": "Image",
			"Environment": held.config["Environment"],
		}, "Code": map[string]string{"ImageUri": held.image}}, true
	case "DELETE 2015-03-31 functions":
		delete(f.functions, last(r, 0))
		return http.StatusNoContent, map[string]any{}, true
	case "PUT 2015-03-31 functions configuration":
		maps.Copy(f.functions[last(r, 1)].config, in)
		return http.StatusOK, map[string]any{}, true
	case "PUT 2017-10-31 functions concurrency":
		lanes := int(in["ReservedConcurrentExecutions"].(float64))
		f.functions[last(r, 1)].lanes = &lanes
		return http.StatusOK, map[string]any{}, true
	case "GET 2019-09-30 functions concurrency":
		return http.StatusOK, map[string]any{"ReservedConcurrentExecutions": f.functions[last(r, 1)].lanes}, true
	case "DELETE 2017-10-31 functions concurrency":
		f.functions[last(r, 1)].lanes = nil
		return http.StatusNoContent, map[string]any{}, true
	}
	return 0, nil, false
}

// eventConfig keeps the MaximumRetryAttempts a deploy puts on the function's asynchronous invocations.
func (f *fakeAWS) eventConfig(operation string, r *http.Request, in map[string]any, _ []byte) (int, any, bool) {
	if operation != "PUT 2019-09-25 functions event-invoke-config" {
		return 0, nil, false
	}
	held := f.functions[last(r, 1)]
	if held.retries == nil {
		held.retries = map[string]any{}
	}
	held.retries[r.URL.Query().Get("Qualifier")] = in["MaximumRetryAttempts"]
	return http.StatusOK, map[string]any{}, true
}

// point changes the version or the words of the live alias, whichever the request names.
func (f *function) point(in map[string]any) {
	if version, given := in["FunctionVersion"].(string); given {
		f.alias = version
	}
	if words, given := in["Description"].(string); given {
		f.words = words
	}
}

// pointed answers a read of the live alias.
func (f *function) pointed() (int, any) {
	if f == nil || f.alias == "" {
		return http.StatusNotFound, errorCode("ResourceNotFoundException")
	}
	return http.StatusOK, map[string]string{"FunctionVersion": f.alias, "Description": f.words}
}

// invoke lets the function call the fake itself, as a guard that moves its own cap does.
func (f *fakeAWS) invoke(body []byte) (int, any, bool) {
	if f.invoked == nil {
		return http.StatusOK, map[string]any{}, true
	}
	f.mu.Unlock()
	defer f.mu.Lock()
	status, answer := f.invoked(body)
	return status, answer, true
}

// publish keeps a version of the function as its settings stand, and gives its number.
func (f *function) publish(in map[string]any) string {
	version := strconv.Itoa(len(f.versions) + 1)
	description, _ := in["Description"].(string)
	f.versions = append(f.versions, map[string]string{"Version": version, "Description": description})
	f.settings = append(f.settings, f.config["Environment"])
	return version
}

//nolint:gocyclo // one scenario, read top to bottom
func (f *fakeAWS) lambdaVersions(operation string, r *http.Request, in map[string]any, body []byte) (int, any, bool) {
	switch operation {
	case "PUT 2015-03-31 functions code":
		f.functions[last(r, 1)].image, _ = in["ImageUri"].(string)
		return http.StatusOK, map[string]any{}, true
	case "POST 2015-03-31 functions versions":
		held := f.functions[last(r, 1)]
		return http.StatusCreated, map[string]string{"Version": held.publish(in)}, true
	case "GET 2015-03-31 functions versions":
		return http.StatusOK, map[string]any{"Versions": f.functions[last(r, 1)].versions}, true
	case opPostAlias, "PUT 2015-03-31 functions aliases":
		held := f.functions[last(r, 1)]
		if operation == "PUT 2015-03-31 functions aliases" {
			held = f.functions[last(r, 2)]
		} else if held.alias != "" {
			return http.StatusConflict, errorCode("ResourceConflictException"), true
		}
		held.point(in)
		return http.StatusOK, map[string]any{}, true
	case "GET 2015-03-31 functions aliases":
		held := f.functions[last(r, 2)]
		status, answer := held.pointed()
		return status, answer, true
	case "POST 2015-03-31 functions policy":
		f.permissions = append(f.permissions, in)
		return http.StatusOK, map[string]any{}, true
	case opInvoke:
		return f.invoke(body)
	case "PUT 2019-09-30 functions provisioned-concurrency",
		"DELETE 2019-09-30 functions provisioned-concurrency":
		return http.StatusOK, map[string]any{}, true
	}
	return 0, nil, false
}

// functionAddress answers the function URL calls on the live alias: a create conflicts with one already there, a read
// gives it and an update changes its sign-in and invoke mode.
func (f *fakeAWS) functionAddress(operation string, r *http.Request, in map[string]any, _ []byte) (int, any, bool) {
	if !strings.HasSuffix(operation, " 2021-10-31 functions url") {
		return 0, nil, false
	}
	held := f.functions[last(r, 1)]
	if r.URL.Query().Get("Qualifier") != "live" {
		return http.StatusBadRequest, errorCode("InvalidParameterValueException"), true
	}
	switch r.Method {
	case http.MethodPost:
		if held.address != nil {
			return http.StatusConflict, errorCode("ResourceConflictException"), true
		}
		held.address = map[string]string{}
	case http.MethodGet:
		if held.address == nil {
			return http.StatusNotFound, errorCode("ResourceNotFoundException"), true
		}
		return http.StatusOK, f.addressOf(held), true
	}
	for _, field := range []string{"AuthType", "InvokeMode"} {
		held.address[field], _ = in[field].(string)
	}
	return http.StatusOK, f.addressOf(held), true
}

func (f *fakeAWS) addressOf(held *function) map[string]string {
	return map[string]string{
		"FunctionUrl": "https://abc.lambda-url.eu-west-1.on.aws/", "AuthType": held.address["AuthType"],
		"InvokeMode": held.address["InvokeMode"],
	}
}

// listAPIs answers one page of the APIs, in id order, from the offset the token names.
func (f *fakeAWS) listAPIs(token string) map[string]any {
	ids := slices.Sorted(maps.Keys(f.apis))
	from, _ := strconv.Atoi(token)
	to := len(ids)
	if f.page > 0 {
		to = min(from+f.page, len(ids))
	}
	items := []map[string]any{}
	for _, id := range ids[from:to] {
		items = append(items, f.apis[id])
	}
	answer := map[string]any{"items": items}
	if to < len(ids) {
		answer["nextToken"] = strconv.Itoa(to)
	}
	return answer
}

func (f *fakeAWS) gateway(operation string, r *http.Request, in map[string]any, _ []byte) (int, any, bool) {
	switch operation {
	case opListAPIs:
		return http.StatusOK, f.listAPIs(r.URL.Query().Get("nextToken")), true
	case "POST v2 apis":
		id := f.id()
		api := map[string]any{
			"apiId": id, "name": in["name"], "protocolType": in["protocolType"],
			"apiEndpoint": "https://" + id + ".execute-api",
		}
		f.apis[id] = api
		f.tagged["arn:aws:apigateway:eu-west-1::/apis/"+id] = tagsFrom(in["tags"])
		return http.StatusCreated, api, true
	case "POST v2 apis integrations":
		return http.StatusCreated, map[string]string{"integrationId": f.id()}, true
	case "DELETE v2 apis":
		delete(f.apis, last(r, 0))
		delete(f.tagged, "arn:aws:apigateway:eu-west-1::/apis/"+last(r, 0))
		return http.StatusNoContent, map[string]any{}, true
	}
	if strings.HasPrefix(operation, "POST v2 apis") {
		return http.StatusCreated, map[string]any{}, true
	}
	return 0, nil, false
}
