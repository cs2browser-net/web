import ServerList from "../serverview/ServerList";
import { useQuery } from "@tanstack/react-query";
import { api } from "@/lib/api/client";
import { useFavouriteServers } from "@/lib/client-storage/favourite-servers";

export default function FavouriteServersPage() {
    const favouriteServers = useFavouriteServers();

    const serverIds = favouriteServers.favouriteIds;
    const { data } = useQuery({ queryKey: ["servers-by-ids", serverIds], queryFn: async () => (await api.getServersByIds({ body: { serverIds } })).body?.servers });

    const servers = data ? { servers: data, count: data.length } : undefined;

    return (
        <div className="w-full">
            <div className="flex flex-row w-full mt-4">
                <div className="flex-1 transition-all duration-300 ease-in-out">
                    <ServerList servers={servers as any} currentPage={1} onPageChange={(x) => { }} pageKind="favourites" />
                </div>
            </div>
        </div>
    )
}