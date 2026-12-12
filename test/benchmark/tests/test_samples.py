"""Request failures must become samples, not successful or missing measurements."""

import json
from unittest.mock import Mock

import pytest
import requests

from test.benchmark.http_client import HttpClient
from test.benchmark.retrieval import run_retrieval


@pytest.mark.parametrize("failure", [requests.ReadTimeout(), requests.ConnectionError()])
def test_connection_failure_returns_retrieval_sample(failure):
    client = Mock(spec=HttpClient)
    client.request.side_effect = failure
    sample = run_retrieval(client, {"question": "question", "dataset_ids": ["dataset"]})
    assert sample.error


def test_retrieval_error_without_message_is_failure():
    response = requests.Response()
    response.status_code = 200
    response._content = b'{"code": 102}'
    client = HttpClient("http://unused.invalid")
    client.request = Mock(return_value=response)
    sample = run_retrieval(client, {})
    assert sample.error


@pytest.mark.parametrize("status,payload", [(503, {"code": 0}), (200, []), (200, None), (200, {}), (200, {"code": 102, "message": ""})])
def test_invalid_retrieval_response_is_failure(status, payload):
    response = requests.Response()
    response.status_code = status
    response._content = json.dumps(payload).encode()
    client = HttpClient("http://unused.invalid")
    client.request = Mock(return_value=response)
    sample = run_retrieval(client, {})
    assert sample.error


def test_successful_empty_retrieval_is_not_a_transport_failure():
    response = requests.Response()
    response.status_code = 200
    response._content = b'{"code": 0, "data": {"chunks": []}}'
    client = HttpClient("http://unused.invalid")
    client.request = Mock(return_value=response)
    sample = run_retrieval(client, {})
    assert sample.error is None
    assert sample.response["data"]["chunks"] == []


def test_programming_errors_are_not_swallowed():
    client = Mock(spec=HttpClient)
    client.request.side_effect = RuntimeError("unexpected bug")
    with pytest.raises(RuntimeError, match="unexpected bug"):
        run_retrieval(client, {})
