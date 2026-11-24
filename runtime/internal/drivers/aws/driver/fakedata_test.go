package driver_test

import (
	"net/http"
	"regexp"
)

func tagPattern() *regexp.Regexp {
	return regexp.MustCompile(`<Key>([^<]*)</Key><Value>([^<]*)</Value>`)
}

//nolint:gocyclo,funlen // one scenario, read top to bottom
func (f *fakeAWS) data(operation string, r *http.Request, in map[string]any, body []byte) (int, any, bool) {
	switch operation {
	case "CreateTable":
		name, _ := in["TableName"].(string)
		f.tagged["arn:aws:dynamodb:eu-west-1:123456789012:table/"+name] = tagsFrom(in["Tags"])
		return http.StatusOK, map[string]any{}, true
	case opDescribeTable:
		name, _ := in["TableName"].(string)
		arn := "arn:aws:dynamodb:eu-west-1:123456789012:table/" + name
		if _, there := f.tagged[arn]; !there {
			return http.StatusBadRequest, errorCode("ResourceNotFoundException"), true
		}
		return http.StatusOK, map[string]any{"Table": map[string]any{"TableArn": arn}}, true
	case opCreateSecret:
		name, _ := in["Name"].(string)
		if _, there := f.secrets[name]; there {
			return http.StatusBadRequest, errorCode("ResourceExistsException"), true
		}
		f.secrets[name], _ = in["SecretString"].(string)
		f.tagged["arn:aws:secretsmanager:eu-west-1:123456789012:secret:"+name] = tagsFrom(in["Tags"])
		return http.StatusOK, map[string]string{"ARN": "arn:secret:" + name}, true
	case "GetResources":
		mappings := []map[string]any{}
		for arn, tags := range f.tagged {
			list := []map[string]string{}
			for key, value := range tags {
				list = append(list, map[string]string{"Key": key, "Value": value})
			}
			mappings = append(mappings, map[string]any{"ResourceARN": arn, "Tags": list})
		}
		return http.StatusOK, map[string]any{"ResourceTagMappingList": mappings}, true
	case "PUT bucket ":
		f.tagged["arn:aws:s3:::"+last(r, 0)] = map[string]string{}
		return http.StatusOK, "", true
	case "PUT bucket lifecycle=":
		f.lifecycle[last(r, 0)] = string(body)
		return http.StatusOK, "", true
	case "PUT bucket tagging=":
		tags := map[string]string{}
		for _, pair := range tagPattern().FindAllStringSubmatch(string(body), -1) {
			tags[pair[1]] = pair[2]
		}
		f.tagged["arn:aws:s3:::"+last(r, 0)] = tags
		return http.StatusOK, "", true
	case opDescribeSecret:
		name, _ := in["SecretId"].(string)
		if _, there := f.secrets[name]; !there {
			return http.StatusBadRequest, errorCode("ResourceNotFoundException"), true
		}
		return http.StatusOK, map[string]string{"ARN": "arn:aws:secretsmanager:eu-west-1:123456789012:secret:" + name}, true
	}
	return 0, nil, false
}

func (f *fakeAWS) schedule(operation string, r *http.Request, in map[string]any, _ []byte) (int, any, bool) {
	switch operation {
	case "POST schedule-groups":
		f.groups[last(r, 0)]++
		if f.groups[last(r, 0)] > 1 {
			return http.StatusConflict, errorCode("ConflictException"), true
		}
		return http.StatusOK, map[string]any{}, true
	case "DELETE schedule-groups":
		return http.StatusOK, map[string]any{}, true
	case "POST schedules":
		if _, there := f.schedules[last(r, 0)]; there {
			return http.StatusConflict, errorCode("ConflictException"), true
		}
		f.schedules[last(r, 0)] = in
		return http.StatusOK, map[string]any{}, true
	case "PUT schedules":
		f.schedules[last(r, 0)] = in
		return http.StatusOK, map[string]any{}, true
	case "DELETE schedules":
		if _, there := f.schedules[last(r, 0)]; !there {
			return http.StatusNotFound, errorCode("ResourceNotFoundException"), true
		}
		delete(f.schedules, last(r, 0))
		return http.StatusOK, map[string]any{}, true
	}
	return 0, nil, false
}
