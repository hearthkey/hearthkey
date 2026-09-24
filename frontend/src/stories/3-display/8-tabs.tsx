import { useState } from 'react';
import { Tabs, TabsList, TabsPanel, TabsTab } from '@/components/primitive';
import { Example } from '../gallery/helpers';

export const story = {
  name: 'Tabs',
  description:
    'Related panels on one page, one at a time, with an indicator that travels to the active tab. A tab takes an optional count, which is how the access page shows how many rows each holds. Controlled with value, which is how the role editor refuses to leave the JSON tab while the document does not parse.',
};

export default function TabsStory() {
  const [tab, setTab] = useState('rules');
  return (
    <>
      <Example label="Three panels">
        <Tabs defaultValue="users">
          <TabsList>
            <TabsTab value="users" count={4}>
              Users
            </TabsTab>
            <TabsTab value="identities" count={6}>
              Identities
            </TabsTab>
            <TabsTab value="groups" count={1}>
              Groups
            </TabsTab>
          </TabsList>
          <TabsPanel value="users">Four people reach this project.</TabsPanel>
          <TabsPanel value="identities">Six machine identities reach this project.</TabsPanel>
          <TabsPanel value="groups">One group reaches this project.</TabsPanel>
        </Tabs>
      </Example>
      <Example label="Controlled" note="value and onValueChange, so a tab can refuse to be left.">
        <Tabs value={tab} onValueChange={(v) => setTab(String(v))}>
          <TabsList>
            <TabsTab value="rules" count={4}>
              Rules
            </TabsTab>
            <TabsTab value="json">JSON</TabsTab>
            <TabsTab value="assigned" count={2}>
              Assigned to
            </TabsTab>
          </TabsList>
          <TabsPanel value="rules">One card per rule.</TabsPanel>
          <TabsPanel value="json">The document itself, editable.</TabsPanel>
          <TabsPanel value="assigned">Who holds this role.</TabsPanel>
        </Tabs>
      </Example>
      <Example label="With one disabled">
        <Tabs defaultValue="a">
          <TabsList>
            <TabsTab value="a">Details</TabsTab>
            <TabsTab value="b">Sessions</TabsTab>
            <TabsTab value="c" disabled>
              Audit log
            </TabsTab>
          </TabsList>
          <TabsPanel value="a">Details.</TabsPanel>
          <TabsPanel value="b">Sessions.</TabsPanel>
        </Tabs>
      </Example>
    </>
  );
}
