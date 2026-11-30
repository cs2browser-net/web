import "@fontsource-variable/rubik";
import "./styles/globals.css";
import { StrictMode } from "react";
import { createRoot } from "react-dom/client";
import { BrowserRouter } from "react-router";
import { Toaster } from "sonner";
import { QueryProvider } from "@/lib/api/Provider";
import { TooltipProvider } from "@/components/ui/tooltip";
import App from "./App";

createRoot(document.getElementById("root")!).render(
    <StrictMode>
        <BrowserRouter>
            <QueryProvider>
                <TooltipProvider>
                    <App />
                </TooltipProvider>
            </QueryProvider>
            <Toaster theme={"dark"} />
        </BrowserRouter>
    </StrictMode>
);
