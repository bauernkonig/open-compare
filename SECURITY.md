# Security

Open Compare is local-first: documents are processed on the user's
machine and are not uploaded. PDF extraction shells out to `pdftotext`;
LibreOffice sidecar (planned) shells out to `soffice` — inputs must
never be passed through a shell.

Report vulnerabilities privately via a GitHub security advisory on this
repository (once public) or by contacting the maintainer. Do not open
public issues with exploit details or real legal documents.
