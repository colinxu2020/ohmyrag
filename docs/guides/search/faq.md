---
sidebar_position: 3
title: FAQ
sidebar_label: FAQ
slug: /search_faq
sidebar_custom_props:
  categoryIcon: LucideCircleHelp
---

# FAQ

**Why can't I find content that already exists in the Dataset?**

The relevant chunks may not meet the **Similarity threshold**, or the query may differ significantly from the wording in the source content. Try lowering the similarity threshold, adjusting the **Keyword similarity weight**, or using more specific keywords.

Also make sure that the target Dataset has been added to the current Search and that the relevant documents have been successfully parsed and indexed.

**Why do my search results contain a lot of irrelevant content?**

Try increasing the **Similarity threshold** to filter out less relevant results.

If your query relies mainly on keywords, proper nouns, or identifiers, you can also increase the **Keyword similarity weight** to give full-text retrieval more weight in hybrid retrieval.

**How should I set the Keyword similarity weight?**

This parameter controls the balance between vector retrieval and full-text retrieval.

Decrease **Keyword similarity weight** to favor semantic matching. Increase it for product names, identifiers, technical terms, and exact matches. Start with the default value and adjust it based on search results.

**Why does Search become slower after I enable the Rerank model?**

When the **Rerank model** is enabled, the system uses the rerank model to further evaluate the relevance of retrieved candidates and reorder them. This introduces additional model calls and processing time.

If result ranking quality is more important, you can enable Rerank. If response speed is more important, you can disable it or reduce **Rerank candidates**.

**Is a higher Similarity threshold always better?**

No. A higher threshold can reduce less relevant results, but it may also filter out useful content, resulting in fewer or even no search results.

Adjust the threshold according to your Dataset and actual search results to achieve a balance between retrieval coverage and result relevance.
