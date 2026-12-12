export interface IReferenceChunk {
  citation_id?: string;
  id: string;
  chunk_id?: string;
  content: null;
  content_with_weight?: string;
  document_id: string;
  doc_id?: string;
  document_name: string;
  docnm_kwd?: string;
  dataset_id: string;
  kb_id?: string;
  image_id: string;
  img_id?: string;
  similarity: number;
  vector_similarity: number;
  term_similarity: number;
  positions: number[][];
  doc_type?: string;
}

export interface IReference {
  chunks: IReferenceChunk[];
  doc_aggs: Docagg[];
  total: number;
}

export interface Docagg {
  count: number;
  doc_id: string;
  doc_name: string;
  url?: string;
}

export interface IToken {
  create_date: string;
  create_time: number;
  tenant_id: string;
  token: string;
  update_date?: any;
  update_time?: any;
}
