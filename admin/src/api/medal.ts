import request from '@/utils/request';

export interface Medal {
  id: number;
  name: string;
  icon: string;
  minutes: number;
  is_enabled: boolean;
}

const endpoint = '/admin/medals';

export function listMedals(): Promise<Medal[]> {
  return request.get(endpoint);
}

export function saveMedal(input: Omit<Medal, 'id'>, id?: number) {
  return id ? request.put(`${endpoint}/${id}`, input) : request.post(endpoint, input);
}

export function deleteMedal(id: number) {
  return request.delete(`${endpoint}/${id}`);
}
