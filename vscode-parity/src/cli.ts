import { execFile } from 'child_process';
import * as vscode from 'vscode';

export interface ParityIssue {
  id: string;
  checker: string;
  severity: 'error' | 'warning';
  message: string;
  file?: string;
  line?: number;
  expected?: string;
  actual?: string;
  fixable: boolean;
  fix_hint?: string;
}

export interface CheckerError {
  checker: string;
  error: string;
}

export interface ParityReport {
  project_dir: string;
  duration_ms: number;
  issues?: ParityIssue[];
  checker_errors?: CheckerError[];
}

export interface FixResult {
  issue_id: string;
  applied: boolean;
  message?: string;
  error?: string;
}

export function getBinaryPath(): string {
  return vscode.workspace.getConfiguration('parity').get<string>('binaryPath', 'parity');
}

function execJSON<T>(args: string[], timeoutMs: number): Promise<T> {
  const bin = getBinaryPath();
  return new Promise((resolve, reject) => {
    execFile(bin, args, { timeout: timeoutMs, maxBuffer: 2 * 1024 * 1024 }, (err, stdout, stderr) => {
      const trimmed = stdout.trim();
      if (trimmed.startsWith('{') || trimmed.startsWith('[')) {
        try {
          resolve(JSON.parse(trimmed) as T);
          return;
        } catch (parseErr) {
          reject(new Error(`Invalid JSON from parity: ${(parseErr as Error).message}`));
          return;
        }
      }

      if (err) {
        const code = (err as NodeJS.ErrnoException).code;
        if (code === 'ENOENT') {
          reject(new Error(`Binary "${bin}" not found. Put parity on PATH or set parity.binaryPath.`));
          return;
        }
        reject(new Error(stderr.trim() || err.message));
        return;
      }

      reject(new Error('parity returned empty output'));
    });
  });
}

export function runParityCheck(projectDir: string): Promise<ParityReport> {
  return execJSON<ParityReport>(['check', '-d', projectDir, '--json'], 10_000);
}

export function runParityFix(projectDir: string, issueId?: string): Promise<FixResult[]> {
  const args = ['fix', '-d', projectDir, '--json'];
  if (issueId) {
    args.push('--id', issueId);
  }
  return execJSON<FixResult[]>(args, 60_000);
}
