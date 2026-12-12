---
sidebar_position: 2
title: Search Settings
sidebar_label: Search Settings
slug: /search_settings
sidebar_custom_props:
  categoryIcon: LucideSettings2
---

# Search Settings

Search Settings allow you to configure the knowledge sources, retrieval strategy, and presentation of search results. After completing the configuration, click **Save**.

## Datasets

Select the Datasets that Search will use. When a user submits a query, the system retrieves relevant content from the selected Datasets.

You can select one or more Datasets. When multiple Datasets are selected, Search retrieves relevant content from all of them simultaneously.

Select Datasets based on the intended use case of the Search. Avoid adding large numbers of Datasets that are unrelated to the search topic, as this may increase the number of irrelevant results.

## Metadata

Use **Metadata** to restrict retrieval by document metadata. Available fields depend on the selected Datasets. This setting filters content; it is not a switch for displaying metadata in results.

## Similarity threshold

Sets the minimum similarity threshold for search results. The UI displays this on a percentage scale: `20` means 20%. It is used to filter out chunks that have low relevance to the query.

Only content with a similarity score that meets or exceeds the threshold is included in the search results.

- Increase the threshold: Filtering becomes stricter, and the results are generally more relevant, but some useful content may be omitted.
- Decrease the threshold: More content can be retrieved, but the number of irrelevant results may also increase.

If there are too many results and their relevance is low, try increasing this value. If Search frequently fails to return the expected content, try decreasing it.

## Keyword similarity weight

Sets the full-text weight in hybrid retrieval. For example, `0.7` means full-text weight `0.7` and vector weight `0.3`.

- Increase it to favor keywords, product names, identifiers, and exact terms.
- Decrease it to favor semantic matches when the query differs from the source wording.

Start with the default value and adjust it based on search results.

## Rerank candidates

Sets the number of candidate chunks that enter the reranking stage.

The system first retrieves candidate content from the Datasets and then determines which results to display from among those candidates. This parameter controls the candidate pool available for subsequent ranking or reranking.

For example, a value of `100` means that up to 100 candidate chunks are selected for subsequent processing.

- Increase the value: Expands the candidate pool and reduces the likelihood that highly relevant content will be missed during initial retrieval, but increases processing overhead.
- Decrease the value: Generally improves search speed, but the smaller candidate pool may omit some relevant content.

For large Datasets or use cases that require broader retrieval coverage, you can increase this value as appropriate.

## Rerank model

Controls whether a rerank model is used to rerank the retrieved results.

When enabled, you must select an available rerank model. The system uses the model to further evaluate the relevance between the query and the candidate chunks, and then reorders the search results.

Reranking can generally improve the quality of the final result ordering, but it introduces additional model calls and increases search latency.

Enable it if search accuracy is the priority. Leave it disabled if response speed is more important or no rerank model has been configured.
