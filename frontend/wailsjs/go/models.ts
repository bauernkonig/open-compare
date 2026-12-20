export namespace service {
	
	export class Change {
	    kind: string;
	    leftIndex: number;
	    rightIndex: number;
	    similarity: number;
	    leftKind: string;
	    rightKind: string;
	    leftText: string;
	    rightText: string;
	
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
	        this.leftBlocks = source["leftBlocks"];
	        this.rightBlocks = source["rightBlocks"];
	        this.similarity = source["similarity"];
	    }
	}
	export class Report {
	    left: DocumentInfo;
	    right: DocumentInfo;
	    engine: string;
	    differ: boolean;
	    stats: Stats;
	    changes: Change[];
	
	    static createFrom(source: any = {}) {
	        return new Report(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.left = this.convertValues(source["left"], DocumentInfo);
	        this.right = this.convertValues(source["right"], DocumentInfo);
	        this.engine = source["engine"];
	        this.differ = source["differ"];
	        this.stats = this.convertValues(source["stats"], Stats);
	        this.changes = this.convertValues(source["changes"], Change);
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

