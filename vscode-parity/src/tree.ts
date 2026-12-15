import * as vscode from 'vscode';
import { ParityIssue, ParityReport } from './cli';

export class IssueItem extends vscode.TreeItem {
  constructor(
    public readonly issue: ParityIssue,
    public readonly projectDir: string
  ) {
    super(issue.message, vscode.TreeItemCollapsibleState.None);

    const loc = issue.file
      ? issue.line
        ? `${issue.file}:${issue.line}`
        : issue.file
      : '';
    this.description = loc ? `${issue.checker} · ${loc}` : issue.checker;

    const tip = new vscode.MarkdownString();
    tip.appendMarkdown(`**${issue.id}**\n\n`);
    if (issue.expected) {
      tip.appendMarkdown(`- **Expected:** \`${issue.expected}\`\n`);
    }
    if (issue.actual) {
      tip.appendMarkdown(`- **Actual:** \`${issue.actual}\`\n`);
    }
    if (issue.fixable && issue.fix_hint) {
      tip.appendMarkdown(`\n**Auto-fix:** ${issue.fix_hint}`);
    }
    this.tooltip = tip;

    this.iconPath =
      issue.severity === 'error'
        ? new vscode.ThemeIcon('error', new vscode.ThemeColor('errorForeground'))
        : new vscode.ThemeIcon('warning', new vscode.ThemeColor('editorWarning.foreground'));

    this.contextValue = issue.fixable ? 'fixableIssue' : 'issue';

    if (issue.file) {
      this.command = {
        command: 'parity.openFile',
        title: 'Open Related File',
        arguments: [projectDir, issue.file, issue.line],
      };
    }
  }
}

export class ParityTreeProvider implements vscode.TreeDataProvider<vscode.TreeItem> {
  private readonly emitter = new vscode.EventEmitter<vscode.TreeItem | undefined>();
  readonly onDidChangeTreeData = this.emitter.event;

  private report?: ParityReport;
  private projectDir = '';
  private errorMessage?: string;

  setReport(projectDir: string, report: ParityReport): void {
    this.projectDir = projectDir;
    this.report = report;
    this.errorMessage = undefined;
    this.emitter.fire(undefined);
  }

  setError(message: string): void {
    this.report = undefined;
    this.errorMessage = message;
    this.emitter.fire(undefined);
  }

  getTreeItem(element: vscode.TreeItem): vscode.TreeItem {
    return element;
  }

  getChildren(): vscode.TreeItem[] {
    if (this.errorMessage) {
      const item = new vscode.TreeItem(this.errorMessage, vscode.TreeItemCollapsibleState.None);
      item.iconPath = new vscode.ThemeIcon('error', new vscode.ThemeColor('errorForeground'));
      return [item];
    }

    if (!this.report) {
      return [];
    }

    const items: vscode.TreeItem[] = [];
    for (const issue of this.report.issues ?? []) {
      items.push(new IssueItem(issue, this.projectDir));
    }
    for (const err of this.report.checker_errors ?? []) {
      const item = new vscode.TreeItem(
        `[${err.checker}] ${err.error}`,
        vscode.TreeItemCollapsibleState.None
      );
      item.iconPath = new vscode.ThemeIcon('warning', new vscode.ThemeColor('editorWarning.foreground'));
      items.push(item);
    }

    if (items.length === 0) {
      const clean = new vscode.TreeItem(
        `All checks passed (${this.report.duration_ms}ms)`,
        vscode.TreeItemCollapsibleState.None
      );
      clean.iconPath = new vscode.ThemeIcon('pass', new vscode.ThemeColor('testing.iconPassed'));
      return [clean];
    }

    return items;
  }
}
