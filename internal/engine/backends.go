//
//  Copyright 2026 The InfiniFlow Authors. All Rights Reserved.
//
//  Licensed under the Apache License, Version 2.0 (the "License");
//  you may not use this file except in compliance with the License.
//  You may obtain a copy of the License at
//
//      http://www.apache.org/licenses/LICENSE-2.0
//
//  Unless required by applicable law or agreed to in writing, software
//  distributed under the License is distributed on an "AS IS" BASIS,
//  WITHOUT WARRANTIES OR CONDITIONS OF ANY KIND, either express or implied.
//  See the License for the specific language governing permissions and
//  limitations under the License.
//

package engine

import (
	"context"
	"fmt"

	"ragflow/internal/engine/elasticsearch"
	"ragflow/internal/engine/infinity"
	"ragflow/internal/engine/oceanbase"
	"ragflow/internal/engine/opengauss"
	"ragflow/internal/engine/opensearch"
	"ragflow/internal/engine/serenedb"
	"ragflow/internal/engine/vastbase"
	"ragflow/internal/server"
)

func newDocEngine(ctx context.Context, engineType string) (DocEngine, error) {
	globalConfig := server.GetConfig()
	switch engineType {
	case "elasticsearch":
		return elasticsearch.NewEngine(ctx, globalConfig.GetElasticsearchConfig())
	case "opensearch":
		return opensearch.NewEngine(ctx, globalConfig.GetOpenSearchConfig())
	case "infinity":
		return infinity.NewEngine(ctx, globalConfig.GetInfinityConfig())
	case "oceanbase", "seekdb":
		connectionConfig, err := globalConfig.ResolveOceanBaseConnection(engineType)
		if err != nil {
			return nil, err
		}
		return oceanbase.NewEngine(engineType, connectionConfig)
	case "serenedb":
		return serenedb.NewEngine(globalConfig.GetSereneDBConfig())
	case "vastbase":
		return vastbase.NewEngine(globalConfig.GetVastbaseConfig())
	case "opengauss":
		return opengauss.NewEngine(globalConfig.GetOpenGaussConfig())
	default:
		return nil, fmt.Errorf("unsupported doc engine type: %s", engineType)
	}
}
