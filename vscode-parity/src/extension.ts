import * as fs from 'fs';
import * as path from 'path';
import * as vscode from 'vscode';
import { runParityCheck, runParityFix } from './cli';
import { IssueItem, ParityTreeProvider } from './tree';

export function activate(context: vscode.ExtensionContext): void {
  const tree = new ParityTreeProvider();
  const statusBar = vscode.window.createStatusBarItem(vscode.StatusBarAlignment.Left, 50);
  statusBar.command = 'parity.refresh';
  statusBar.tooltip = 'Click to run Parity check';

  context.subscriptions.push(
    vscode.window.registerTreeDataProvider('parityIssues', tree),
    statusBar
  );

  const getWorkspaceDir = (): string | undefined =>
    vscode.workspace.workspaceFolders?.[0]?.uri.fsPath;

  const refresh = async (): Promise<void> => {
    const dir = getWorkspaceDir();
    if (!dir) {
      statusBar.hide();
      return;
    }

    statusBar.text = '$(sync~spin) Parity';
    statusBar.show();

    try {
      const report = await runParityCheck(dir);
      tree.setReport(dir, report);

      const issues = report.issues ?? [];
      const errors = issues.filter((i) => i.severity === 'error').length;
      const warnings = issues.filter((i) => i.severity === 'warning').length;

      if (errors > 0) {
        statusBar.text = `$(error) Parity: ${errors} err`;
      } else if (warnings > 0) {
        statusBar.text = `$(warning) Parity: ${warnings} warn`;
      } else {
        statusBar.text = '$(pass) Parity';
      }
    } catch (err) {
      const msg = (err as Error).message;
      tree.setError(msg);
      statusBar.text = '$(error) Parity: error';
    }
  };

  const applyFix = async (issueId?: string): Promise<void> => {
    const dir = getWorkspaceDir();
    if (!dir) {
      return;
    }

    await vscode.window.withProgress(
      {
        location: vscode.ProgressLocation.Notification,
        title: issueId ? `Parity: Fixing ${issueId}...` : 'Parity: Applying fixes...',
      },
      async () => {
        try {
          const results = await runParityFix(dir, issueId);
          const applied = results.filter((r) => r.applied).length;
          const failed = results.filter((r) => !r.applied);

          if (failed.length > 0) {
            vscode.window.showErrorMessage(
              `Parity fix failed: ${failed.map((f) => `${f.issue_id} (${f.error})`).join(', ')}`
            );
          } else if (applied > 0) {
            vscode.window.showInformationMessage(`Parity fixed ${applied} issue(s).`);
          } else {
            vscode.window.showInformationMessage('Parity: Nothing to fix.');
          }
        } catch (err) {
          vscode.window.showErrorMessage(`Parity fix error: ${(err as Error).message}`);
        }
      }
    );

    await refresh();
  };

  context.subscriptions.push(
    vscode.commands.registerCommand('parity.refresh', refresh),
    vscode.commands.registerCommand('parity.fixAll', () => applyFix()),
    vscode.commands.registerCommand('parity.fixIssue', (item?: IssueItem) => {
      if (item?.issue?.id) {
        return applyFix(item.issue.id);
      }
    }),
    vscode.commands.registerCommand(
      'parity.openFile',
      async (projectDir?: string, relFile?: string, line?: number) => {
        if (!projectDir || !relFile) {
          return;
        }
        const fullPath = path.join(projectDir, relFile);
        if (!fs.existsSync(fullPath) || !fs.statSync(fullPath).isFile()) {
          return;
        }
        const doc = await vscode.workspace.openTextDocument(fullPath);
        const editor = await vscode.window.showTextDocument(doc);
        if (line && line > 0) {
          const pos = new vscode.Position(line - 1, 0);
          editor.selection = new vscode.Selection(pos, pos);
          editor.revealRange(new vscode.Range(pos, pos), vscode.TextEditorRevealType.InCenter);
        }
      }
    )
  );

  let timer: ReturnType<typeof setTimeout> | undefined;
  const scheduleRefresh = (): void => {
    if (timer) {
      clearTimeout(timer);
    }
    timer = setTimeout(() => {
      void refresh();
    }, 400);
  };

  for (const glob of ['**/.env*', '**/*compose*.y*ml', '**/migrations/*.sql']) {
    const watcher = vscode.workspace.createFileSystemWatcher(glob);
    watcher.onDidChange(scheduleRefresh);
    watcher.onDidCreate(scheduleRefresh);
    watcher.onDidDelete(scheduleRefresh);
    context.subscriptions.push(watcher);
  }

  context.subscriptions.push({
    dispose: () => {
      if (timer) {
        clearTimeout(timer);
      }
    },
  });

  void refresh();
}

export function deactivate(): void {}
