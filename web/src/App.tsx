import type { ReactNode } from "react";
import { Route, Routes, useParams } from "react-router";
import PageLayout from "@/components/layouts/PageLayout";
import AdminPage from "@/components/pages/AdminPage";
import ApiDocsPage from "@/components/pages/ApiDocsPage";
import ChangelogPage from "@/components/pages/ChangelogPage";
import ContactPage from "@/components/pages/ContactPage";
import DonationPage from "@/components/pages/DonationPage";
import FavouriteServersPage from "@/components/pages/FavouritesPage";
import GroupPage from "@/components/pages/GroupPage";
import HiddenServersPage from "@/components/pages/HiddenServersPage";
import HomePage from "@/components/pages/HomePage";
import MetricsPage from "@/components/pages/MetricsPage";
import ServerPage from "@/components/pages/ServerPage";


function Page({ children }: { children: ReactNode }) {
    return <div className="flex flex-row justify-between mx-2 md:mx-auto md:max-w-[80%] items-center">{children}</div>;
}

function GamemodeRoute() {
    const { gamemode } = useParams();
    return <Page><HomePage gamemode={gamemode} /></Page>;
}

function ServerRoute() {
    const { serverid } = useParams();
    return <Page><ServerPage serverid={serverid} /></Page>;
}

export default function App() {
    return (
        <Routes>
            <Route element={<PageLayout />}>
                <Route index element={<Page><HomePage /></Page>} />
                <Route path="gamemode/:gamemode" element={<GamemodeRoute />} />
                <Route path="server/:serverid" element={<ServerRoute />} />
                <Route path="favorites" element={<Page><FavouriteServersPage /></Page>} />
                <Route path="hidden-servers" element={<Page><HiddenServersPage /></Page>} />
                <Route path="metrics" element={<Page><MetricsPage /></Page>} />
                <Route path="api-docs" element={<ApiDocsPage />} />
                <Route path="changelog" element={<ChangelogPage />} />
                <Route path="contact" element={<Page><ContactPage /></Page>} />
                <Route path="donate" element={<Page><DonationPage /></Page>} />
                <Route path="group" element={<GroupPage />} />
                <Route path="admin" element={<Page><AdminPage /></Page>} />
                <Route path="*" element={<Page><p className="w-full py-16 text-center text-gray-400">This page could not be found.</p></Page>} />
            </Route>
        </Routes>
    );
}
