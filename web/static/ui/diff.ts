/**
 * UI Components - Diff viewer
 * Unified diff rendering with inline and side-by-side modes
 */

interface DiffOptions {
	oldText: string;
	newText: string;
	mode?: 'inline' | 'side-by-side';
	contextLines?: number;
}

/**
 * Compute a unified diff between two strings
 */
export function computeDiff(oldText: string, newText: string, contextLines = 3): DiffHunk[] {
	const oldLines = oldText.split('\n');
	const newLines = newText.split('\n');
	
	const hunks: DiffHunk[] = [];
	let oldStart = 0;
	let newStart = 0;
	
	while (oldStart < oldLines.length || newStart < newLines.length) {
		// Find matching prefix
		let prefixLen = 0;
		while (
			oldStart + prefixLen < oldLines.length &&
			newStart + prefixLen < newLines.length &&
			oldLines[oldStart + prefixLen] === newLines[newStart + prefixLen]
		) {
			prefixLen++;
		}
		
		if (prefixLen > 0) {
			// Add context lines
			const context = Math.min(prefixLen, contextLines);
			oldStart += context;
			newStart += context;
			prefixLen -= context;
		}
		
		// Find matching suffix
		let oldEnd = oldLines.length;
		let newEnd = newLines.length;
		let suffixLen = 0;
		while (
			oldEnd - suffixLen - 1 >= oldStart &&
			newEnd - suffixLen - 1 >= newStart &&
			oldLines[oldEnd - suffixLen - 1] === newLines[newEnd - suffixLen - 1]
		) {
			suffixLen++;
		}
		
		if (suffixLen > 0) {
			const context = Math.min(suffixLen, contextLines);
			oldEnd -= context;
			newEnd -= context;
			suffixLen -= context;
		}
		
		// Create hunk
		const oldChunk = oldLines.slice(oldStart, oldEnd);
		const newChunk = newLines.slice(newStart, newEnd);
		
		if (oldChunk.length > 0 || newChunk.length > 0) {
			hunks.push({
				oldStart: oldStart + 1,
				oldLines: oldChunk.length,
				newStart: newStart + 1,
				newLines: newChunk.length,
				lines: [
					...oldChunk.map(line => ({ type: 'remove' as const, content: line })),
					...newChunk.map(line => ({ type: 'add' as const, content: line })),
				],
			});
		}
		
		oldStart = oldEnd + suffixLen;
		newStart = newEnd + suffixLen;
	}
	
	return hunks;
}

interface DiffHunk {
	oldStart: number;
	oldLines: number;
	newStart: number;
	newLines: number;
	lines: Array<{ type: 'add' | 'remove' | 'context'; content: string }>;
}

interface DiffLine {
	type: 'add' | 'remove' | 'context';
	content: string;
	oldLineNum?: number;
	newLineNum?: number;
}

/**
 * Render diff as HTML
 */
export function renderDiff(oldText: string, newText: string, mode: 'inline' | 'side-by-side' = 'inline'): string {
	const hunks = computeDiff(oldText, newText);
	
	if (mode === 'side-by-side') {
		return renderSideBySideDiff(hunks);
	}
	return renderInlineDiff(hunks);
}

function renderInlineDiff(hunks: DiffHunk[]): string {
	if (hunks.length === 0) {
		return '<div class="diff-empty">No changes</div>';
	}
	
	let html = '<div class="diff diff-inline">';
	let oldLineNum = 0;
	let newLineNum = 0;
	
	for (const hunk of hunks) {
		html += `<div class="diff-hunk">`;
		html += `<div class="diff-hunk-header">@@ -${hunk.oldStart},${hunk.oldLines} +${hunk.newStart},${hunk.newLines} @@</div>`;
		
		for (const line of hunk.lines) {
			const lineClass = line.type === 'add' ? 'diff-add' : line.type === 'remove' ? 'diff-remove' : 'diff-context';
			const prefix = line.type === 'add' ? '+' : line.type === 'remove' ? '-' : ' ';
			
			if (line.type === 'add') {
				newLineNum++;
				html += `<div class="diff-line ${lineClass}" data-line="${newLineNum}"><span class="diff-prefix">${prefix}</span><span class="diff-content">${escapeHtml(line.content)}</span></div>`;
			} else if (line.type === 'remove') {
				oldLineNum++;
				html += `<div class="diff-line ${lineClass}" data-line="${oldLineNum}"><span class="diff-prefix">${prefix}</span><span class="diff-content">${escapeHtml(line.content)}</span></div>`;
			} else {
				oldLineNum++;
				newLineNum++;
				html += `<div class="diff-line ${lineClass}" data-old-line="${oldLineNum}" data-new-line="${newLineNum}"><span class="diff-prefix">${prefix}</span><span class="diff-content">${escapeHtml(line.content)}</span></div>`;
			}
		}
		
		html += `</div>`;
	}
	
	html += `</div>`;
	return html;
}

function renderSideBySideDiff(hunks: DiffHunk[]): string {
	if (hunks.length === 0) {
		return '<div class="diff-empty">No changes</div>';
	}
	
	let html = '<div class="diff diff-side-by-side">';
	html += `
		<div class="diff-pane diff-old">
			<div class="diff-pane-header">Original</div>
			<div class="diff-pane-content">`;
	
	let oldLineNum = 0;
	for (const hunk of hunks) {
		for (const line of hunk.lines) {
			if (line.type === 'remove' || line.type === 'context') {
				oldLineNum++;
				const lineClass = line.type === 'remove' ? 'diff-remove' : 'diff-context';
				html += `<div class="diff-line ${lineClass}" data-line="${oldLineNum}"><span class="diff-line-num">${oldLineNum}</span><span class="diff-content">${escapeHtml(line.content)}</span></div>`;
			} else if (line.type === 'add') {
				html += `<div class="diff-line diff-placeholder"></div>`;
			}
		}
	}
	
	html += `
			</div>
		</div>
		<div class="diff-pane diff-new">
			<div class="diff-pane-header">Nuevo</div>
			<div class="diff-pane-content">`;
	
	let newLineNum = 0;
	for (const hunk of hunks) {
		for (const line of hunk.lines) {
			if (line.type === 'add' || line.type === 'context') {
				newLineNum++;
				const lineClass = line.type === 'add' ? 'diff-add' : 'diff-context';
				html += `<div class="diff-line ${lineClass}" data-line="${newLineNum}"><span class="diff-line-num">${newLineNum}</span><span class="diff-content">${escapeHtml(line.content)}</span></div>`;
			} else if (line.type === 'remove') {
				html += `<div class="diff-line diff-placeholder"></div>`;
			}
		}
	}
	
	html += `
			</div>
		</div>
	</div>`;
	
	return html;
}

/**
 * Highlight inline changes within a line (word-level diff)
 */
export function highlightInlineChanges(oldLine: string, newLine: string): { oldHtml: string; newHtml: string } {
	// Simple word-based diff
	const oldWords = oldLine.split(/(\s+)/);
	const newWords = newLine.split(/(\s+)/);
	
	// This is a simplified version - a full implementation would use Myers diff algorithm
	let oldHtml = escapeHtml(oldLine);
	let newHtml = escapeHtml(newLine);
	
	return { oldHtml, newHtml };
}

function escapeHtml(text: string): string {
	const div = document.createElement('div');
	div.textContent = text;
	return div.innerHTML;
}