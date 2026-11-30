import { useEffect, useState } from "react";
import SearchBox from "../serverview/SearchBox";
import ServerList from "../serverview/ServerList";
import Filters from "../serverview/Filters";
import FiltersMobile from "../serverview/FiltersMobile";
import { useQuery } from "@tanstack/react-query";
import { api, type ServerAndServerData } from "@/lib/api/client";
import { useFiltersStore } from "@/lib/filters/store";
import Gamemodes from "../serverview/Gamemodes";
import { useHiddenServers } from "@/lib/client-storage/hidden-servers";

export default function HomePage({ gamemode }: { gamemode?: string }) {
    const [page, setPage] = useState(1);

    const [filtersOpen, setFiltersOpen] = useState(false);
    const filters = useFiltersStore();
    const hiddenServers = useHiddenServers();

    const { data: filtersData } = useQuery({ queryKey: ["filters"], queryFn: async () => (await api.getFilters({})).body });

    useEffect(() => {
        if (filtersData) {
            filters.setFiltersData(filtersData);
        }
    }, [filtersData]);

    const query = {
        page: page - 1,
        searchBarQuery: filters.filters.serverName,
        showFullServers: filters.filters.showFullServers,
        hideEmptyServers: filters.filters.hideEmptyServers,
        showPings: filters.filters.pings.show,
        hidePings: filters.filters.pings.hide,
        showVersions: filters.filters.versions.show,
        hideVersions: filters.filters.versions.hide,
        showContinents: filters.filters.continents.show,
        hideContinents: filters.filters.continents.hide,
        showCountries: filters.filters.countries.show,
        hideCountries: filters.filters.countries.hide,
        showMaps: filters.filters.maps.show,
        hideMaps: filters.filters.maps.hide,
        playersSort: filters.sortingState.players,
        pingSort: filters.sortingState.ping,
        gamemode,
        hiddenServers: hiddenServers.hiddenIds
    };
    const { data } = useQuery({ queryKey: ["servers", query], queryFn: async () => (await api.searchServers({ body: query })).body });

    return (
        <div className="w-full">
            <Gamemodes gamemode={gamemode} />
            <SearchBox onToggleFilters={() => setFiltersOpen(!filtersOpen)} servers={data as { servers: ServerAndServerData[]; count: number } | undefined} />
            <div className="flex flex-row w-full mt-4">
                <div className="flex-1 transition-all duration-300 ease-in-out">
                    <ServerList servers={data as { servers: ServerAndServerData[]; count: number } | undefined} currentPage={page} onPageChange={(x) => {
                        setPage(x)

                        window.scrollTo({ top: 0, behavior: 'smooth' });
                    }} pageKind={"server-list"} />
                </div>
                <div className="hidden md:block">
                    <Filters isOpen={filtersOpen} />
                </div>
            </div>
            <div className="md:hidden">
                <FiltersMobile isOpen={filtersOpen} onClose={() => setFiltersOpen(false)} />
            </div>
        </div>
    )
}