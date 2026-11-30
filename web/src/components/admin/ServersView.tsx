import { FormEvent, useState } from "react";
import { Card, CardContent, CardDescription, CardHeader, CardTitle } from "@/components/ui/card";
import { Input } from "@/components/ui/input";
import { Button } from "@/components/ui/button";
import { useMutation, useQuery } from "@tanstack/react-query";
import { adminAuth, api, type ServerAndServerData } from "@/lib/api/client";
import { toast } from "sonner";

interface ServersViewProps {
    password: string;
}

export default function ServersView({ password }: ServersViewProps) {
    const [addressInput, setAddressInput] = useState("");
    const [searchAddress, setSearchAddress] = useState("");
    const [newStatus, setNewStatus] = useState(0);

    const { data: server, isLoading, refetch } = useQuery({
        queryKey: ["admin-server", searchAddress],
        queryFn: async () => ((await api.getServerByAddress({ address: searchAddress }, adminAuth(password))).body ?? null) as (Partial<ServerAndServerData> & Pick<ServerAndServerData, "Server">) | null,
        enabled: !!password && !!searchAddress,
    });

    const recheckMutation = useMutation({
        mutationFn: ({ password, serverId }: { password: string, serverId: string }) => api.recheckServer({ serverId }, adminAuth(password)),
        onSuccess: () => {
            toast.success("Server recheck queued");
            refetch();
        },
        onError: () => toast.error("Failed to recheck server")
    });

    const hideMutation = useMutation({
        mutationFn: ({ password, serverId }: { password: string, serverId: string }) => api.hideServer({ serverId }, adminAuth(password)),
        onSuccess: () => {
            toast.success("Server hidden");
            refetch();
        },
        onError: () => toast.error("Failed to hide server")
    });

    const setStatusMutation = useMutation({
        mutationFn: ({ password, serverId, status }: { password: string, serverId: string, status: number }) => api.setServerStatus({ serverId, body: { status } }, adminAuth(password)),
        onSuccess: () => {
            toast.success("Server status updated");
            refetch();
        },
        onError: () => toast.error("Failed to update server status")
    });

    const isMutating = recheckMutation.isPending || hideMutation.isPending || setStatusMutation.isPending;

    const handleSearch = (e: FormEvent) => {
        e.preventDefault();
        setSearchAddress(addressInput.trim());
    };

    return (
        <div className="space-y-4">
            <Card>
                <CardHeader>
                    <CardTitle>Server Lookup</CardTitle>
                    <CardDescription>Search for a server by IP:Port address</CardDescription>
                </CardHeader>
                <CardContent>
                    <form onSubmit={handleSearch} className="flex gap-2">
                        <Input
                            placeholder="e.g. 192.168.1.1:27015"
                            value={addressInput}
                            onChange={(e) => setAddressInput(e.target.value)}
                        />
                        <Button type="submit" disabled={!addressInput.trim()}>Search</Button>
                    </form>
                </CardContent>
            </Card>

            {searchAddress && (
                <Card>
                    <CardHeader>
                        <CardTitle>Server Info</CardTitle>
                        <CardDescription>{searchAddress}</CardDescription>
                    </CardHeader>
                    <CardContent>
                        {isLoading ? (
                            <div className="text-muted-foreground">Loading...</div>
                        ) : !server ? (
                            <div className="text-muted-foreground">No server found for <span className="font-mono">{searchAddress}</span></div>
                        ) : (
                            <div className="space-y-6">
                                <div className="grid gap-4 md:grid-cols-2">
                                    <div className="space-y-3">
                                        <h3 className="text-sm font-semibold text-muted-foreground uppercase tracking-wide">General</h3>
                                        <div className="space-y-1 text-sm">
                                            <div className="flex justify-between">
                                                <span className="text-muted-foreground">ID</span>
                                                <span className="font-mono text-xs">{server.Server.id}</span>
                                            </div>
                                            <div className="flex justify-between">
                                                <span className="text-muted-foreground">Address</span>
                                                <span className="font-mono">{server.Server.address}</span>
                                            </div>
                                            <div className="flex justify-between">
                                                <span className="text-muted-foreground">Country</span>
                                                <span>{server.Server.country}</span>
                                            </div>
                                            <div className="flex justify-between">
                                                <span className="text-muted-foreground">Status</span>
                                                <span className="font-mono">{server.Server.status}</span>
                                            </div>
                                            <div className="flex justify-between">
                                                <span className="text-muted-foreground">Last Updated</span>
                                                <span>{server.Server.lastUpdated ? new Date(server.Server.lastUpdated).toLocaleString() : "Never"}</span>
                                            </div>
                                        </div>
                                    </div>

                                    {server.ServerData && (
                                        <div className="space-y-3">
                                            <h3 className="text-sm font-semibold text-muted-foreground uppercase tracking-wide">Server Data</h3>
                                            <div className="space-y-1 text-sm">
                                                <div className="flex justify-between">
                                                    <span className="text-muted-foreground">Hostname</span>
                                                    <span className="truncate max-w-[60%]">{server.ServerData.hostname}</span>
                                                </div>
                                                <div className="flex justify-between">
                                                    <span className="text-muted-foreground">Map</span>
                                                    <span>{server.ServerData.map}</span>
                                                </div>
                                                <div className="flex justify-between">
                                                    <span className="text-muted-foreground">Players</span>
                                                    <span>{server.ServerData.playersCount} / {server.ServerData.maxPlayers}</span>
                                                </div>
                                                <div className="flex justify-between">
                                                    <span className="text-muted-foreground">Bots</span>
                                                    <span>{server.ServerData.botsCount}</span>
                                                </div>
                                                <div className="flex justify-between">
                                                    <span className="text-muted-foreground">Version</span>
                                                    <span className="font-mono text-xs">{server.ServerData.version}</span>
                                                </div>
                                                <div className="flex justify-between">
                                                    <span className="text-muted-foreground">Secure</span>
                                                    <span className={server.ServerData.secure ? "text-green-400" : "text-red-400"}>{server.ServerData.secure ? "Yes" : "No"}</span>
                                                </div>
                                                <div className="flex justify-between">
                                                    <span className="text-muted-foreground">Tags</span>
                                                    <span className="text-xs truncate max-w-[60%]">{server.ServerData.tags || "—"}</span>
                                                </div>
                                            </div>
                                        </div>
                                    )}
                                </div>

                                <div className="border-t border-gray-700/50 pt-4">
                                    <h3 className="text-sm font-semibold text-muted-foreground uppercase tracking-wide mb-3">Actions</h3>
                                    <div className="flex flex-wrap gap-3 items-center">
                                        <Button
                                            size="sm"
                                            variant="outline"
                                            onClick={() => recheckMutation.mutate({ password, serverId: server.Server.id })}
                                            disabled={isMutating}
                                        >
                                            Recheck
                                        </Button>
                                        <Button
                                            size="sm"
                                            variant="outline"
                                            onClick={() => hideMutation.mutate({ password, serverId: server.Server.id })}
                                            disabled={isMutating}
                                        >
                                            Hide
                                        </Button>
                                        <div className="flex items-center gap-2">
                                            <Input
                                                type="number"
                                                min={0}
                                                max={9}
                                                value={newStatus}
                                                onChange={(e) => setNewStatus(Math.min(9, Math.max(0, Number(e.target.value))))}
                                                className="w-20 h-9"
                                            />
                                            <Button
                                                size="sm"
                                                onClick={() => setStatusMutation.mutate({ password, serverId: server.Server.id, status: newStatus })}
                                                disabled={isMutating}
                                            >
                                                Set Status
                                            </Button>
                                        </div>
                                    </div>
                                </div>
                            </div>
                        )}
                    </CardContent>
                </Card>
            )}
        </div>
    );
}
