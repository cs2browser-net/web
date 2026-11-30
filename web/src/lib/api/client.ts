import { Client, type Server, type ServerData } from "@/lib/sdk";

export const api = new Client().app;

export const adminAuth = (password: string): RequestInit => ({ headers: { authorization: `Bearer ${password}` } });

export type ServerAndServerData = { Server: Server; ServerData: ServerData };
