#
#  Copyright 2026 The InfiniFlow Authors. All Rights Reserved.
#
#  Licensed under the Apache License, Version 2.0 (the "License");
#  you may not use this file except in compliance with the License.
#  You may obtain a copy of the License at
#
#      http://www.apache.org/licenses/LICENSE-2.0
#
#  Unless required by applicable law or agreed to in writing, software
#  distributed under the License is distributed on an "AS IS" BASIS,
#  WITHOUT WARRANTIES OR CONDITIONS OF ANY KIND, either express or implied.
#  See the License for the specific language governing permissions and
#  limitations under the License.

from typing import Optional, Any

import requests

from .modules.chunk import Chunk
from .modules.dataset import DataSet


class RAGFlow:
    def __init__(self, api_key, base_url, version="v1"):
        """
        api_url: http://<host_address>/api/v1
        """
        self.user_key = api_key
        self.api_url = f"{base_url}/api/{version}"
        self.authorization_header = {"Authorization": "{} {}".format("Bearer", self.user_key)}

    def post(self, path, json=None, stream=False, files=None):
        res = requests.post(url=self.api_url + path, json=json, headers=self.authorization_header, stream=stream, files=files)
        return res

    def get(self, path, params=None, json=None):
        res = requests.get(url=self.api_url + path, params=params, headers=self.authorization_header, json=json)
        return res

    def delete(self, path, json):
        res = requests.delete(url=self.api_url + path, json=json, headers=self.authorization_header)
        return res

    def put(self, path, json):
        res = requests.put(url=self.api_url + path, json=json, headers=self.authorization_header)
        return res

    def patch(self, path, json):
        res = requests.patch(url=self.api_url + path, json=json, headers=self.authorization_header)
        return res

    def create_dataset(
        self,
        name: str,
        parse_type: int = 1,
        parser_id: str | None = None,
        pipeline_id: str | None = None,
        embedding_model: Optional[str] = None,
        permission: str = "me",
        parser_config: Optional[DataSet.ParserConfig] = None,
        language: Optional[str] = None,
        *,
        pipeline_version_id: str | None = None,
    ) -> DataSet:
        """Create a dataset with a builtin parser or an ingestion pipeline.

        ``parse_type=1`` selects a builtin parser and defaults ``parser_id`` to
        ``"general"``. ``parse_type=2`` selects an ingestion pipeline and requires
        ``pipeline_id`` and a pinned ``pipeline_version_id``.
        """
        if parser_id is not None and not isinstance(parser_id, str):
            raise ValueError("parser_id must be a string")
        if pipeline_id is not None and not isinstance(pipeline_id, str):
            raise ValueError("pipeline_id must be a string")
        parser_id = parser_id.strip() if parser_id is not None else None
        pipeline_id = pipeline_id.strip() if pipeline_id is not None else None

        if parse_type == 1:
            if pipeline_id:
                raise ValueError("pipeline_id must not be set when parse_type is 1 (BuiltIn)")
            if parser_id == "":
                raise ValueError("parser_id must not be empty when parse_type is 1 (BuiltIn)")
            selection = {"parser_id": parser_id or "general"}
        elif parse_type == 2:
            if parser_id:
                raise ValueError("parser_id must not be set when parse_type is 2 (Pipeline)")
            if not pipeline_id:
                raise ValueError("pipeline_id is required when parse_type is 2 (Pipeline)")
            selection = {"pipeline_id": pipeline_id}
        else:
            raise ValueError("parse_type must be 1 (BuiltIn) or 2 (Pipeline)")

        payload: dict[str, Any] = {
            "name": name,
            "parse_type": parse_type,
            "permission": permission,
            **selection,
        }
        if embedding_model is not None:
            payload["embedding_model"] = embedding_model
        if parser_config is not None:
            payload["parser_config"] = parser_config.to_json()
        if language is not None:
            payload["language"] = language

        if pipeline_version_id is not None:
            payload["pipeline_version_id"] = pipeline_version_id

        res = self.post("/datasets", payload)
        res = res.json()
        if res.get("code") == 0:
            return DataSet(self, res["data"])
        raise Exception(res["message"])

    def delete_datasets(self, ids: list[str] | None = None, delete_all: bool = False):
        res = self.delete("/datasets", {"ids": ids, "delete_all": delete_all})
        res = res.json()
        if res.get("code") != 0:
            raise Exception(res["message"])

    def get_dataset(self, name: str):
        _list = self.list_datasets(name=name)
        if len(_list) > 0:
            return _list[0]
        raise Exception("Dataset %s not found" % name)

    def list_datasets(
        self, page: int = 1, page_size: int = 30, orderby: str = "create_time", desc: bool = True, id: str | None = None, ids: list[str] | None = None, name: str | None = None
    ) -> list[DataSet]:
        if id and ids:
            raise ValueError("Cannot use both 'id' and 'ids' parameters at the same time.")

        res = self.get(
            "/datasets",
            {
                "page": page,
                "page_size": page_size,
                "orderby": orderby,
                "desc": desc,
                "id": id,
                "ids": ids,
                "name": name,
            },
        )
        res = res.json()
        result_list = []
        if res.get("code") == 0:
            for data in res["data"]:
                result_list.append(DataSet(self, data))
            return result_list
        raise Exception(res["message"])

    def retrieve(
        self,
        dataset_ids,
        document_ids=None,
        question="",
        page=1,
        page_size=30,
        similarity_threshold=0.2,
        vector_similarity_weight=0.3,
        top_k=1024,
        rerank_id: str | None = None,
        keyword: bool = False,
        cross_languages: list[str] | None = None,
        metadata_condition: dict | None = None,
        use_kg: bool = False,
    ):
        if document_ids is None:
            document_ids = []
        data_json = {
            "page": page,
            "page_size": page_size,
            "similarity_threshold": similarity_threshold,
            "vector_similarity_weight": vector_similarity_weight,
            "top_k": top_k,
            "rerank_id": rerank_id,
            "keyword": keyword,
            "question": question,
            "dataset_ids": dataset_ids,
            "document_ids": document_ids,
            "cross_languages": cross_languages,
            "metadata_condition": metadata_condition,
            "use_kg": use_kg,
        }
        # Send a POST request to the backend service (using requests library as an example, actual implementation may vary)
        res = self.post("/retrieval", json=data_json)
        res = res.json()
        if res.get("code") == 0:
            chunks = []
            for chunk_data in res["data"].get("chunks"):
                chunk = Chunk(self, chunk_data)
                chunks.append(chunk)
            return chunks
        raise Exception(res.get("message"))
