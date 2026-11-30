import ServerList from "../serverview/ServerList";
import { useQuery } from "@tanstack/react-query";
import { api } from "@/lib/api/client";
import { useHiddenServers } from "@/lib/client-storage/hidden-servers";

export default function HiddenServersPage() {
    const hiddenServers = useHiddenServers();

    const serverIds = hiddenServers.hiddenIds;
    const { data } = useQuery({ queryKey: ["servers-by-ids", serverIds], queryFn: async () => (await api.getServersByIds({ body: { serverIds } })).body?.servers });

    const servers = data ? { servers: data, count: data.length } : undefined;

    return (
        <div className="w-full">
            <div className="flex flex-row w-full mt-4">
                <div className="flex-1 transition-all duration-300 ease-in-out">
                    <ServerList servers={servers as any} currentPage={1} onPageChange={(x) => { }} pageKind={"hidden"} />
                </div>
            </div>
        </div>
    )
}