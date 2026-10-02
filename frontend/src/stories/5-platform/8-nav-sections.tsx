import {
  Building2Icon,
  FolderIcon,
  IdCardIcon,
  KeyRoundIcon,
  LayoutGridIcon,
  ServerCogIcon,
  SettingsIcon,
  ShieldIcon,
  UserRoundIcon,
  UsersRoundIcon,
} from 'lucide-react';
import { NavItem, NavSection } from '@/components/platform';
import { Example, Row } from '../gallery/helpers';

export const story = {
  name: 'Navigation sections',
  description:
    "The left navigation's three sections: the project's own pages under its name as plain text, then Instance, then Administration: the instance's pages for an instance admin, or, for a user an organization owns, that organization alone (its name isolated). A row marks itself with data-status=\"active\" when its route is the one on screen; here that is set by hand.",
};

function ProjectSection({ heading }: { heading: string }) {
  return (
    <NavSection heading={<bdi>{heading}</bdi>}>
      <NavItem href="#" data-status="active">
        <KeyRoundIcon />
        Secrets
      </NavItem>
      <NavItem href="#">
        <ShieldIcon />
        Access Control
      </NavItem>
      <NavItem href="#">
        <SettingsIcon />
        Settings
      </NavItem>
    </NavSection>
  );
}

export default function NavSectionsStory() {
  return (
    <Example label="The rail" note="a project, the instance, and what only an admin sees.">
      <Row className="items-start gap-8">
        <nav aria-label="Sections" className="w-56 space-y-4">
          <ProjectSection heading="Homelab" />
          <NavSection heading="Instance">
            <NavItem href="#">
              <FolderIcon />
              Projects
            </NavItem>
            <NavItem href="#">
              <IdCardIcon />
              Identities
            </NavItem>
          </NavSection>
          <NavSection heading="Administration">
            <NavItem href="#">
              <UserRoundIcon />
              Users
            </NavItem>
            <NavItem href="#">
              <UsersRoundIcon />
              Groups
            </NavItem>
            <NavItem href="#">
              <LayoutGridIcon />
              All projects
            </NavItem>
            <NavItem href="#">
              <ServerCogIcon />
              Instance settings
            </NavItem>
          </NavSection>
        </nav>
        <nav aria-label="Sections, right to left" className="w-56 space-y-4">
          <ProjectSection heading="مشروع الشبكة" />
        </nav>
        <nav aria-label="Sections, owned by an organization" className="w-56 space-y-4">
          <NavSection heading="Administration">
            <NavItem href="#">
              <Building2Icon />
              <bdi className="truncate">Acme</bdi>
            </NavItem>
          </NavSection>
        </nav>
      </Row>
    </Example>
  );
}
