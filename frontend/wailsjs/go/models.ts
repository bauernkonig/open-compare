export namespace main {

	export class ExportResult {
	    staleReason: string;

	    static createFrom(source: any = {}) {
	        return new ExportResult(source);
	    }

	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.staleReason = source["staleReason"];
	    }
	}

}

export namespace model {

	export class MoveRange {
	    id: number;
	    start: number;
	    end: number;
	    otherBlock: number;

	    static createFrom(source: any = {}) {
	        return new MoveRange(source);
	    }

	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.id = source["id"];
	        this.start = source["start"];
	        this.end = source["end"];
	        this.otherBlock = source["otherBlock"];
	    }
	}

}

export namespace render {

	export class PreviewMerge {
	    row: number;
	    column: number;
	    columnSpan: number;
	    rowSpan: number;

	    static createFrom(source: any = {}) {
	        return new PreviewMerge(source);
	    }

	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.row = source["row"];
	        this.column = source["column"];
	        this.columnSpan = source["columnSpan"];
	        this.rowSpan = source["rowSpan"];
	    }
	}
	export class PreviewGrid {
	    rowKinds: string[];
	    merges?: PreviewMerge[];

	    static createFrom(source: any = {}) {
	        return new PreviewGrid(source);
	    }

	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.rowKinds = source["rowKinds"];
	        this.merges = this.convertValues(source["merges"], PreviewMerge);
	    }

		convertValues(a: any, classs: any, asMap: boolean = false): any {
		    if (!a) {
		        return a;
		    }
		    if (a.slice && a.map) {
		        return (a as any[]).map(elem => this.convertValues(elem, classs));
		    } else if ("object" === typeof a) {
		        if (asMap) {
		            for (const key of Object.keys(a)) {
		                a[key] = new classs(a[key]);
		            }
		            return a;
		        }
		        return new classs(a);
		    }
		    return a;
		}
	}
	export class PreviewLayout {
	    align?: string;
	    left?: number;
	    right?: number;
	    firstLine?: number;
	    before?: number;
	    after?: number;

	    static createFrom(source: any = {}) {
	        return new PreviewLayout(source);
	    }

	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.align = source["align"];
	        this.left = source["left"];
	        this.right = source["right"];
	        this.firstLine = source["firstLine"];
	        this.before = source["before"];
	        this.after = source["after"];
	    }
	}

	export class PreviewRun {
	    moveId?: number;
	    grid?: PreviewGrid;
	    separator?: string;
	    kind: string;
	    text: string;
	    bold?: boolean;
	    italic?: boolean;
	    underline?: boolean;
	    strike?: boolean;
	    font?: string;
	    size?: number;
	    color?: string;

	    static createFrom(source: any = {}) {
	        return new PreviewRun(source);
	    }

	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.moveId = source["moveId"];
	        this.grid = this.convertValues(source["grid"], PreviewGrid);
	        this.separator = source["separator"];
	        this.kind = source["kind"];
	        this.text = source["text"];
	        this.bold = source["bold"];
	        this.italic = source["italic"];
	        this.underline = source["underline"];
	        this.strike = source["strike"];
	        this.font = source["font"];
	        this.size = source["size"];
	        this.color = source["color"];
	    }

		convertValues(a: any, classs: any, asMap: boolean = false): any {
		    if (!a) {
		        return a;
		    }
		    if (a.slice && a.map) {
		        return (a as any[]).map(elem => this.convertValues(elem, classs));
		    } else if ("object" === typeof a) {
		        if (asMap) {
		            for (const key of Object.keys(a)) {
		                a[key] = new classs(a[key]);
		            }
		            return a;
		        }
		        return new classs(a);
		    }
		    return a;
		}
	}
	export class PreviewParagraph {
	    layout?: PreviewLayout;
	    merges?: PreviewMerge[];
	    rowKinds?: string[];
	    table?: boolean;
	    leftIndex: number;
	    rightIndex: number;
	    style: string;
	    styleChange: string;
	    break: string;
	    runs: PreviewRun[];

	    static createFrom(source: any = {}) {
	        return new PreviewParagraph(source);
	    }

	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.layout = this.convertValues(source["layout"], PreviewLayout);
	        this.merges = this.convertValues(source["merges"], PreviewMerge);
	        this.rowKinds = source["rowKinds"];
	        this.table = source["table"];
	        this.leftIndex = source["leftIndex"];
	        this.rightIndex = source["rightIndex"];
	        this.style = source["style"];
	        this.styleChange = source["styleChange"];
	        this.break = source["break"];
	        this.runs = this.convertValues(source["runs"], PreviewRun);
	    }

		convertValues(a: any, classs: any, asMap: boolean = false): any {
		    if (!a) {
		        return a;
		    }
		    if (a.slice && a.map) {
		        return (a as any[]).map(elem => this.convertValues(elem, classs));
		    } else if ("object" === typeof a) {
		        if (asMap) {
		            for (const key of Object.keys(a)) {
		                a[key] = new classs(a[key]);
		            }
		            return a;
		        }
		        return new classs(a);
		    }
		    return a;
		}
	}

}

export namespace report {

	export class Change {
	    kind: string;
	    leftIndex: number;
	    rightIndex: number;
	    similarity: number;
	    leftKind: string;
	    rightKind: string;
	    leftText: string;
	    rightText: string;
	    movedFrom?: model.MoveRange[];
	    movedTo?: model.MoveRange[];

	    static createFrom(source: any = {}) {
	        return new Change(source);
	    }

	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.kind = source["kind"];
	        this.leftIndex = source["leftIndex"];
	        this.rightIndex = source["rightIndex"];
	        this.similarity = source["similarity"];
	        this.leftKind = source["leftKind"];
	        this.rightKind = source["rightKind"];
	        this.leftText = source["leftText"];
	        this.rightText = source["rightText"];
	        this.movedFrom = this.convertValues(source["movedFrom"], model.MoveRange);
	        this.movedTo = this.convertValues(source["movedTo"], model.MoveRange);
	    }

		convertValues(a: any, classs: any, asMap: boolean = false): any {
		    if (!a) {
		        return a;
		    }
		    if (a.slice && a.map) {
		        return (a as any[]).map(elem => this.convertValues(elem, classs));
		    } else if ("object" === typeof a) {
		        if (asMap) {
		            for (const key of Object.keys(a)) {
		                a[key] = new classs(a[key]);
		            }
		            return a;
		        }
		        return new classs(a);
		    }
		    return a;
		}
	}
	export class DocumentInfo {
	    path: string;
	    format: string;
	    blocks: number;

	    static createFrom(source: any = {}) {
	        return new DocumentInfo(source);
	    }

	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.path = source["path"];
	        this.format = source["format"];
	        this.blocks = source["blocks"];
	    }
	}
	export class Stats {
	    kept: number;
	    inserted: number;
	    deleted: number;
	    modified: number;
	    moves?: number;
	    leftBlocks: number;
	    rightBlocks: number;
	    similarity: number;

	    static createFrom(source: any = {}) {
	        return new Stats(source);
	    }

	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.kept = source["kept"];
	        this.inserted = source["inserted"];
	        this.deleted = source["deleted"];
	        this.modified = source["modified"];
	        this.moves = source["moves"];
	        this.leftBlocks = source["leftBlocks"];
	        this.rightBlocks = source["rightBlocks"];
	        this.similarity = source["similarity"];
	    }
	}

}

export namespace service {

	export class Report {
	    previewId: string;
	    redlineError: string;
	    left: report.DocumentInfo;
	    right: report.DocumentInfo;
	    engine: string;
	    differ: boolean;
	    stats: report.Stats;
	    changes: report.Change[];
	    redline: render.PreviewParagraph[];

	    static createFrom(source: any = {}) {
	        return new Report(source);
	    }

	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.previewId = source["previewId"];
	        this.redlineError = source["redlineError"];
	        this.left = this.convertValues(source["left"], report.DocumentInfo);
	        this.right = this.convertValues(source["right"], report.DocumentInfo);
	        this.engine = source["engine"];
	        this.differ = source["differ"];
	        this.stats = this.convertValues(source["stats"], report.Stats);
	        this.changes = this.convertValues(source["changes"], report.Change);
	        this.redline = this.convertValues(source["redline"], render.PreviewParagraph);
	    }

		convertValues(a: any, classs: any, asMap: boolean = false): any {
		    if (!a) {
		        return a;
		    }
		    if (a.slice && a.map) {
		        return (a as any[]).map(elem => this.convertValues(elem, classs));
		    } else if ("object" === typeof a) {
		        if (asMap) {
		            for (const key of Object.keys(a)) {
		                a[key] = new classs(a[key]);
		            }
		            return a;
		        }
		        return new classs(a);
		    }
		    return a;
		}
	}

}

