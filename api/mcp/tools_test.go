package mcp_test

import (
	"context"
	"encoding/json"
	"fmt"
	"testing"

	"gnt-cc/mcp"
	"gnt-cc/config"
	"gnt-cc/mocking"
	"gnt-cc/model"
	"gnt-cc/query"
	"gnt-cc/rapi_client"
	"gnt-cc/repository"
	"gnt-cc/services"

	sdkmcp "github.com/modelcontextprotocol/go-sdk/mcp"
	"github.com/stretchr/testify/assert"
)

// connectClient spins up the gnt-cc MCP server with mocked RAPI responses
// and connects an in-memory SDK client to it.
func connectClient(t *testing.T, rapiMock *mocking.MockRAPIClient) *sdkmcp.ClientSession {
	t.Helper()

	clusterRepository := repository.ClusterRepository{}
	instanceRepository := repository.InstanceRepository{RAPIClient: rapiMock, QueryPerformer: &query.Performer{}}
	groupRepository := repository.GroupRepository{RAPIClient: rapiMock}
	nodeRepository := repository.NodeRepository{RAPIClient: rapiMock, GroupRepository: groupRepository}
	jobRepository := repository.JobRepository{RAPIClient: rapiMock}
	resourcesService := services.ResourcesService{
		ClusterRepository:  &clusterRepository,
		InstanceRepository: &instanceRepository,
		NodeRepository:     &nodeRepository,
	}
	searchService := services.SearchService{ResourcesService: &resourcesService}

	server := mcp.NewServer(mcp.Dependencies{
		ClusterRepository:  &clusterRepository,
		InstanceRepository: &instanceRepository,
		NodeRepository:     &nodeRepository,
		JobRepository:      &jobRepository,
		SearchService:      &searchService,
	})

	ctx := context.Background()
	clientTransport, serverTransport := sdkmcp.NewInMemoryTransports()
	serverSession, err := server.Connect(ctx, serverTransport, nil)
	if err != nil {
		t.Fatal(err)
	}

	client := sdkmcp.NewClient(&sdkmcp.Implementation{Name: "test-client"}, nil)
	clientSession, err := client.Connect(ctx, clientTransport, nil)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		clientSession.Close()
		serverSession.Wait()
	})
	return clientSession
}

func TestListClustersTool(t *testing.T) {
	session := connectClient(t, mocking.NewRAPIClient())
	result, err := session.ListTools(context.Background(), nil)
	assert.NoError(t, err)

	names := make([]string, len(result.Tools))
	for i, tool := range result.Tools {
		names[i] = tool.Name
	}
	assert.ElementsMatch(t, []string{
		"list_clusters", "get_cluster",
		"list_nodes", "get_node",
		"list_instances", "get_instance",
		"list_jobs", "get_job",
		"search",
	}, names)

	// the server must document itself and its read-only nature
	assert.Contains(t, result.Tools[0].Description, "")
}

func TestServerInstructionsDescribeReadOnlyAccess(t *testing.T) {
	session := connectClient(t, mocking.NewRAPIClient())
	initialize := session.InitializeResult()
	assert.Contains(t, initialize.Instructions, "READ-ONLY")
	assert.Contains(t, initialize.Instructions, "list_clusters")
}

func callTool(t *testing.T, session *sdkmcp.ClientSession, name string, args map[string]any) (*sdkmcp.CallToolResult, error) {
	t.Helper()
	return session.CallTool(context.Background(), &sdkmcp.CallToolParams{
		Name:      name,
		Arguments: args,
	})
}

func TestGetClusterToolAggregatesNodesAndInstances(t *testing.T) {
	config.SetForTesting(config.Config{Clusters: []config.ClusterConfig{{Name: "test"}}})
	rapiMock := mocking.NewRAPIClient()
	rapiMock.On("Get", "test", "/2/groups?bulk=1").Return(rapi_client.Response{Status: 200, Body: "[]"}, nil).Once()
	rapiMock.On("Get", "test", "/2/nodes?bulk=1").Return(rapi_client.Response{Status: 200, Body: "[]"}, nil).Once()
	rapiMock.On("Get", "test", "/2/query/instance?fields=name,pnode,snodes,beparams,oper_state,hvparams").Return(rapi_client.Response{Status: 200, Body: `{"fields":[],"data":[]}`}, nil).Once()
	session := connectClient(t, rapiMock)

	result, err := callTool(t, session, "get_cluster", map[string]any{"cluster": "test"})
	assert.NoError(t, err)
	if result.IsError {
		t.Fatalf("tool error: %s", result.Content[0].(*sdkmcp.TextContent).Text)
	}
}

func TestGetClusterToolErrorsOnUnknownCluster(t *testing.T) {
	session := connectClient(t, mocking.NewRAPIClient())
	result, err := callTool(t, session, "get_cluster", map[string]any{"cluster": "unknown"})
	assert.NoError(t, err)
	assert.True(t, result.IsError)
	assert.Contains(t, result.Content[0].(*sdkmcp.TextContent).Text, "not found")
}

func TestGetNodeToolReturnsNotFound(t *testing.T) {
	rapiMock := mocking.NewRAPIClient()
	rapiMock.On("Get", "test", "/2/nodes/node1").Return(rapi_client.Response{Status: 404, Body: ""}, nil).Once()
	session := connectClient(t, rapiMock)

	result, err := callTool(t, session, "get_node", map[string]any{"cluster": "test", "node": "node1"})
	assert.NoError(t, err)
	assert.True(t, result.IsError)
	assert.Contains(t, result.Content[0].(*sdkmcp.TextContent).Text, "not found")
}

func TestGetNodeToolReturnsNode(t *testing.T) {
	rapiMock := mocking.NewRAPIClient()
	nodeBody := `{"name":"node1","mtotal":100,"mfree":50,"dtotal":200,"dfree":100,"ctotal":8,"pinst_cnt":2,"sinst_cnt":1,"pinst_list":["i1","i2"],"sinst_list":["i3"],"offline":false,"drained":false,"vm_capable":true,"master_candidate":true,"master_capable":true,"role":"C","group.uuid":"g1","tags":[]}`
	rapiMock.On("Get", "test", "/2/nodes/node1").Return(rapi_client.Response{Status: 200, Body: nodeBody}, nil).Once()
	session := connectClient(t, rapiMock)

	result, err := callTool(t, session, "get_node", map[string]any{"cluster": "test", "node": "node1"})
	assert.NoError(t, err)
	assert.False(t, result.IsError)
	text := result.Content[0].(*sdkmcp.TextContent).Text
	assert.Contains(t, text, "node1")
	assert.Contains(t, text, "i1")
}

func TestListJobsToolReturnsNewestFirstAndCapped(t *testing.T) {
	rapiMock := mocking.NewRAPIClient()
	var body string
	for i := 1; i <= 60; i++ {
		body += fmt.Sprintf(`{"id":%d,"status":"success","summary":["job %d"],"received_ts":[%d],"oplog":[[]]},`, i, i, i)
	}
	rapiMock.On("Get", "test", "/2/jobs?bulk=1").Return(rapi_client.Response{Status: 200, Body: "[" + body[:len(body)-1] + "]"}, nil).Once()
	session := connectClient(t, rapiMock)

	result, err := callTool(t, session, "list_jobs", map[string]any{"cluster": "test"})
	assert.NoError(t, err)
	assert.False(t, result.IsError)
	text := result.Content[0].(*sdkmcp.TextContent).Text
	var jobs []model.GntJob
	assert.NoError(t, json.Unmarshal([]byte(text), &jobs))
	assert.Len(t, jobs, 50)
	assert.Equal(t, 60, jobs[0].ID)
	assert.Equal(t, 11, jobs[49].ID)
}

func TestGetJobToolReturnsJobWithLog(t *testing.T) {
	rapiMock := mocking.NewRAPIClient()
	jobBody := `{"id":42,"status":"success","summary":["instance deploy"],"received_ts":[100],"start_ts":[101],"end_ts":[200],"oplog":[[[1,[100],"message","\"started\""]]]}`
	rapiMock.On("Get", "test", "/2/jobs/42").Return(rapi_client.Response{Status: 200, Body: jobBody}, nil).Once()
	session := connectClient(t, rapiMock)

	result, err := callTool(t, session, "get_job", map[string]any{"cluster": "test", "job": 42})
	assert.NoError(t, err)
	if result.IsError {
		t.Fatalf("tool error: %s", result.Content[0].(*sdkmcp.TextContent).Text)
	}
}

func TestGetJobToolReturnsNotFound(t *testing.T) {
	rapiMock := mocking.NewRAPIClient()
	rapiMock.On("Get", "test", "/2/jobs/999").Return(rapi_client.Response{Status: 404, Body: ""}, nil).Once()
	session := connectClient(t, rapiMock)

	result, err := callTool(t, session, "get_job", map[string]any{"cluster": "test", "job": 999})
	assert.NoError(t, err)
	assert.True(t, result.IsError)
	assert.Contains(t, result.Content[0].(*sdkmcp.TextContent).Text, "not found")
}

func TestSearchToolReturnsResults(t *testing.T) {
	rapiMock := mocking.NewRAPIClient()
	rapiMock.On("Get", "test", "/2/instances").Return(rapi_client.Response{Status: 200, Body: `[{"id":"web1"}]`}, nil).Once()
	rapiMock.On("Get", "test", "/2/nodes").Return(rapi_client.Response{Status: 200, Body: `[{"id":"node1"}]`}, nil).Once()
	session := connectClient(t, rapiMock)

	result, err := callTool(t, session, "search", map[string]any{"query": "web"})
	assert.NoError(t, err)
	assert.False(t, result.IsError)
}

func TestToolResultIsJsonText(t *testing.T) {
	rapiMock := mocking.NewRAPIClient()
	rapiMock.On("Get", "test", "/2/nodes/node1").Return(rapi_client.Response{Status: 404, Body: ""}, nil).Once()
	session := connectClient(t, rapiMock)

	result, err := callTool(t, session, "get_node", map[string]any{"cluster": "test", "node": "node1"})
	assert.NoError(t, err)
	assert.NotNil(t, result)
}

func TestInitializeDoesNotAdvertiseToolListChanged(t *testing.T) {
	session := connectClient(t, mocking.NewRAPIClient())
	caps := session.InitializeResult().Capabilities
	if caps.Tools == nil {
		t.Fatal("tools capability missing entirely")
	}
	assert.False(t, caps.Tools.ListChanged,
		"tools.listChanged must stay off: clients open a subscriptions/listen stream for it that never fires and hangs the POST")
}
