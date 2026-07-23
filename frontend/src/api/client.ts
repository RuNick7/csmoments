export class ApiError extends Error {
  code: string;
  status: number;

  constructor(status: number, code: string, message: string) {
    super(message);
    this.code = code;
    this.status = status;
  }
}

async function request<T>(path: string, init?: RequestInit): Promise<T> {
  const res = await fetch(`/api/v1${path}`, {
    credentials: "include",
    headers: init?.body instanceof FormData ? undefined : { "Content-Type": "application/json" },
    ...init,
  });

  if (!res.ok) {
    let code = "unknown_error";
    let message = `request failed with status ${res.status}`;
    try {
      const body = await res.json();
      code = body?.error?.code ?? code;
      message = body?.error?.message ?? message;
    } catch {
      // response had no JSON body — fall back to the generic message above
    }
    throw new ApiError(res.status, code, message);
  }

  if (res.status === 204) {
    return undefined as T;
  }
  return res.json() as Promise<T>;
}

export interface User {
  id: string;
  email: string;
  display_name: string;
}

export interface Demo {
  id: string;
  status: "uploaded" | "processing" | "ready" | "failed";
  original_filename: string;
  raw_size_bytes: number;
  map_name?: string;
  error_message?: string;
  uploaded_at: string;
  duration_seconds?: number;
  team0_name?: string;
  team0_score?: number;
  team1_name?: string;
  team1_score?: number;
  players?: DemoPlayer[];
  rounds?: DemoRound[];
}

export interface DemoPlayer {
  steam_id64: number;
  player_name: string;
  team_index: number;
  kills: number;
  deaths: number;
  assists: number;
  adr: number;
  rating_approx?: number;
  entry_kills: number;
  is_uploader: boolean;
}

export interface DemoRound {
  round_number: number;
  winner_team_index?: number;
  win_reason: string;
}

export interface StorageStatus {
  demo_count: number;
  demo_count_max: number;
  total_bytes: number;
  total_bytes_max: number;
  accepting_uploads: boolean;
}

export interface Presigned {
  url: string;
  expires_at: string;
  filename: string;
}

export const api = {
  register: (email: string, password: string, displayName: string) =>
    request<User>("/auth/register", {
      method: "POST",
      body: JSON.stringify({ email, password, display_name: displayName }),
    }),

  login: (email: string, password: string) =>
    request<User>("/auth/login", { method: "POST", body: JSON.stringify({ email, password }) }),

  logout: () => request<void>("/auth/logout", { method: "POST" }),

  me: () => request<User>("/auth/me"),

  status: () => request<StorageStatus>("/status"),

  listDemos: (status?: string) => request<Demo[]>(`/demos${status ? `?status=${status}` : ""}`),

  getDemo: (id: string) => request<Demo>(`/demos/${id}`),

  deleteDemo: (id: string) => request<void>(`/demos/${id}`, { method: "DELETE" }),

  downloadDemo: (id: string) => request<Presigned>(`/demos/${id}/download`),

  downloadLog: (id: string) => request<Presigned>(`/demos/${id}/log`),

  uploadDemo: (file: File, onProgress: (fraction: number) => void): Promise<Demo> => {
    return new Promise((resolve, reject) => {
      const xhr = new XMLHttpRequest();
      xhr.open("POST", "/api/v1/demos");
      xhr.withCredentials = true;

      xhr.upload.onprogress = (e) => {
        if (e.lengthComputable) onProgress(e.loaded / e.total);
      };

      xhr.onload = () => {
        let body: unknown;
        try {
          body = JSON.parse(xhr.responseText);
        } catch {
          reject(new ApiError(xhr.status, "unknown_error", "malformed response"));
          return;
        }
        if (xhr.status >= 200 && xhr.status < 300) {
          resolve(body as Demo);
        } else {
          const err = body as { error?: { code?: string; message?: string } };
          reject(new ApiError(xhr.status, err.error?.code ?? "unknown_error", err.error?.message ?? "upload failed"));
        }
      };
      xhr.onerror = () => reject(new ApiError(0, "network_error", "network error during upload"));

      const form = new FormData();
      form.append("file", file);
      xhr.send(form);
    });
  },
};
