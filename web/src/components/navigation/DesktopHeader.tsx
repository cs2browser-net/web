import { Link } from "react-router";
import { NavigationMenu, NavigationMenuContent, NavigationMenuItem, NavigationMenuLink, NavigationMenuList, NavigationMenuTrigger, navigationMenuTriggerStyle } from "../ui/navigation-menu";
import { navigationItems } from "./Routes";
import { ListItem } from "../ui/list-item";
import AddServer from "../server/AddServer";

export default function DesktopHeader() {
    return (
        <NavigationMenu>
            <NavigationMenuList>
                <NavigationMenuItem>
                    <AddServer />
                </NavigationMenuItem>
                <NavigationMenuItem>
                    <NavigationMenuLink asChild className={navigationMenuTriggerStyle()}>
                        <a href="https://github.com/cs2browser-net/web">GitHub</a>
                    </NavigationMenuLink>
                </NavigationMenuItem>
                <NavigationMenuItem>
                    <NavigationMenuLink asChild className={navigationMenuTriggerStyle()}>
                        <Link to="/donate">Donate</Link>
                    </NavigationMenuLink>
                </NavigationMenuItem>
                <NavigationMenuItem>
                    <NavigationMenuLink asChild className={navigationMenuTriggerStyle()}>
                        <Link to="/group">Group</Link>
                    </NavigationMenuLink>
                </NavigationMenuItem>
                {Object.entries(navigationItems).map(([key, category]) => (
                    <NavigationMenuItem key={key}>
                        <NavigationMenuTrigger>{category.title}</NavigationMenuTrigger>
                        <NavigationMenuContent>
                            <ul className="grid w-75 gap-3 p-4 md:w-87.5 md:grid-cols-1 lg:w-100">
                                {category.routes.map((item) => (
                                    <ListItem
                                        key={item.href}
                                        title={item.title}
                                        href={item.href}
                                        icon={item.icon}
                                        iconClassName={item.iconClassName}
                                    >
                                        {item.description}
                                    </ListItem>
                                ))}
                            </ul>
                        </NavigationMenuContent>
                    </NavigationMenuItem>
                ))}
            </NavigationMenuList>
        </NavigationMenu>
    )
}