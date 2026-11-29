import { marked } from 'marked';
import DOMPurify from 'dompurify';

// renders user supplied markdown to sanitized html
export const markdown = (txt: string) => DOMPurify.sanitize(marked.parse(txt, { async: false }) as string);

// length in characters (code points), as counted by the server
export const char_count = (txt: string) => [...txt].length;
